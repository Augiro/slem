package library

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/game"
)

// slamTrack is one entry of SLAM's TrackSettings.xml. StartPos and EndPos are
// byte offsets into the track's WAV data.
type slamTrack struct {
	Name     string `xml:"name"`
	Hotkey   string `xml:"hotkey"`
	Volume   int    `xml:"volume"`
	StartPos int64  `xml:"startpos"`
	EndPos   int64  `xml:"endpos"`
}

type slamSettings struct {
	Tracks []slamTrack `xml:",any"`
}

// ImportResult says what an import did.
type ImportResult struct {
	Imported int
	Skipped  []string
}

// SLAMFolder finds the game's library in the folder the user picked: either
// the folder itself or SLAM's install folder containing it.
func SLAMFolder(picked string, g game.Game) (string, error) {
	for _, dir := range []string{filepath.Join(picked, g.Key), picked} {
		if m, _ := filepath.Glob(filepath.Join(escapeGlob(dir), "*.[wW][aA][vV]")); len(m) > 0 {
			return dir, nil
		}
	}
	return "", fmt.Errorf("no SLAM tracks for %s found in %s", g.Name, picked)
}

func escapeGlob(s string) string {
	if filepath.Separator == '\\' {
		// Backslash is the separator on Windows, so escape with classes.
		return strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]").Replace(s)
	}
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "*", `\*`, "?", `\?`).Replace(s)
}

// ImportSLAM copies a SLAM library folder, including binds, volumes and trims.
// Tracks whose name is already taken are skipped.
func (l *Library) ImportSLAM(dir string) (ImportResult, error) {
	var res ImportResult
	settings := map[string]slamTrack{}
	b, err := os.ReadFile(filepath.Join(dir, "TrackSettings.xml"))
	switch {
	case err == nil:
		var s slamSettings
		if err := xml.Unmarshal(bytes.TrimPrefix(b, []byte("\ufeff")), &s); err != nil {
			return res, fmt.Errorf("cannot read TrackSettings.xml: %w", err)
		}
		for _, t := range s.Tracks {
			settings[t.Name] = t
		}
	case !errors.Is(err, fs.ErrNotExist):
		return res, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return res, err
	}
	imported := map[string]Track{}
	taken := map[string]bool{}
	for _, t := range l.Tracks() {
		taken[t.Hotkey] = true
	}
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if !e.Type().IsRegular() || !strings.EqualFold(ext, ".wav") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ext)
		src := filepath.Join(dir, e.Name())
		if l.Exists(name) || ValidName(name) != nil {
			res.Skipped = append(res.Skipped, name)
			continue
		}
		rate, err := wavByteRate(src)
		if err != nil {
			res.Skipped = append(res.Skipped, name)
			continue
		}
		if err := copyFile(src, l.Path(name)); err != nil {
			return res, err
		}
		res.Imported++

		t := Track{Name: name, Volume: 100}
		if s, ok := settings[name]; ok {
			t.Volume = min(max(s.Volume, 0), 200)
			if game.ValidKey(s.Hotkey) && !taken[s.Hotkey] {
				t.Hotkey, taken[s.Hotkey] = s.Hotkey, true
			}
			if s.EndPos > 0 && s.EndPos > s.StartPos {
				t.TrimStart = float64(max(s.StartPos, 0)) / rate
				t.TrimEnd = float64(s.EndPos) / rate
			}
		}
		imported[name] = t
	}

	if err := l.Refresh(); err != nil {
		return res, err
	}
	var names []string
	for name := range imported {
		names = append(names, name)
	}
	return res, l.Update(names, func(t *Track) {
		from := imported[t.Name]
		t.Volume, t.Hotkey, t.TrimStart, t.TrimEnd = from.Volume, from.Hotkey, from.TrimStart, from.TrimEnd
	})
}

// wavByteRate returns how many bytes of the file's data make one second, for
// the mono files SLAM produced.
func wavByteRate(path string) (float64, error) {
	c, err := audio.ReadWAVFile(path)
	if err != nil {
		return 0, err
	}
	return float64(c.Rate) * 2, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}
