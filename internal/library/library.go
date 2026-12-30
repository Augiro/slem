// Package library manages the tracks of one game on disk.
package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/game"
)

const settingsFile = "tracks.json"

// Track is one sound. TrimEnd of zero means it plays to the end.
type Track struct {
	Name      string   `json:"name"`
	Hotkey    string   `json:"hotkey,omitempty"`
	Volume    int      `json:"volume"`
	TrimStart float64  `json:"trimStart,omitempty"`
	TrimEnd   float64  `json:"trimEnd,omitempty"`
	Tags      []string `json:"tags,omitempty"` // derived, never read back
}

// Trimmed reports whether the track has a trim set.
func (t Track) Trimmed() bool { return t.TrimStart > 0 || t.TrimEnd > 0 }

func (t Track) isDefault() bool { return t.Hotkey == "" && t.Volume == 100 && !t.Trimmed() }

// Library is the folder of WAV files for one game.
type Library struct {
	mu     sync.Mutex
	dir    string
	game   game.Game
	tracks []Track
}

// Open reads the library in dir, creating the folder if needed.
func Open(dir string, g game.Game) (*Library, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	l := &Library{dir: dir, game: g}
	return l, l.Refresh()
}

// Dir returns the library folder.
func (l *Library) Dir() string { return l.dir }

// Path returns the WAV file of the named track.
func (l *Library) Path(name string) string { return filepath.Join(l.dir, name+".wav") }

// Refresh rescans the folder.
func (l *Library) Refresh() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.refresh()
}

func (l *Library) refresh() error {
	saved := map[string]Track{}
	b, err := os.ReadFile(filepath.Join(l.dir, settingsFile))
	switch {
	case err == nil:
		var list []Track
		if err := json.Unmarshal(b, &list); err != nil {
			return fmt.Errorf("%s is damaged: %w", settingsFile, err)
		}
		for _, t := range list {
			saved[t.Name] = t
		}
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return err
	}
	tracks := []Track{}
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if e.IsDir() || !strings.EqualFold(ext, ".wav") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ext)
		t, ok := saved[name]
		if !ok {
			t = Track{Volume: 100}
		}
		t.Name, t.Tags = name, nil
		tracks = append(tracks, t)
	}
	// Track numbers follow SLAM, which listed files in NTFS order.
	slices.SortFunc(tracks, func(a, b Track) int {
		return strings.Compare(strings.ToUpper(a.Name), strings.ToUpper(b.Name))
	})
	makeTags(tracks, l.game)
	l.tracks = tracks
	return nil
}

func (l *Library) save() error {
	var list []Track
	for _, t := range l.tracks {
		if !t.isDefault() {
			t.Tags = nil
			list = append(list, t)
		}
	}
	path := filepath.Join(l.dir, settingsFile)
	if len(list) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", b, 0o644); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// Tracks returns a copy of the tracks in number order.
func (l *Library) Tracks() []Track {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.tracks)
}

// Entries returns the tracks as the game config needs them.
func (l *Library) Entries() []game.Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]game.Entry, len(l.tracks))
	for i, t := range l.tracks {
		out[i] = game.Entry{Name: t.Name, Tags: t.Tags, Hotkey: t.Hotkey}
	}
	return out
}

// Get returns the named track.
func (l *Library) Get(name string) (Track, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if i := l.index(name); i >= 0 {
		return l.tracks[i], true
	}
	return Track{}, false
}

func (l *Library) index(name string) int {
	return slices.IndexFunc(l.tracks, func(t Track) bool { return t.Name == name })
}

// Update changes the settings of the named tracks and saves them.
func (l *Library) Update(names []string, change func(*Track)) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, name := range names {
		i := l.index(name)
		if i < 0 {
			return fmt.Errorf("no track called %q", name)
		}
		change(&l.tracks[i])
	}
	return l.save()
}

// SetHotkey binds key to a track, or removes the bind if key is empty.
func (l *Library) SetHotkey(name, key string) error {
	if key != "" {
		if !game.ValidKey(key) {
			return fmt.Errorf("%q is not a key the game knows", key)
		}
		for _, t := range l.Tracks() {
			if t.Hotkey == key && t.Name != name {
				return fmt.Errorf("%q is already assigned to %s", key, t.Name)
			}
		}
	}
	return l.Update([]string{name}, func(t *Track) { t.Hotkey = key })
}

// ValidName checks that name can be used as a file name on Windows.
func ValidName(name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("the name cannot be empty")
	}
	if strings.ContainsAny(name, `<>:"/\|?*`) || strings.ContainsFunc(name, func(r rune) bool { return r < 0x20 }) {
		return fmt.Errorf("%q contains characters that are not allowed", name)
	}
	if strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return errors.New("the name cannot end with a dot or a space")
	}
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	reserved := []string{"CON", "PRN", "AUX", "NUL"}
	for i := range 10 {
		reserved = append(reserved, "COM"+strconv.Itoa(i), "LPT"+strconv.Itoa(i))
	}
	if slices.Contains(reserved, base) {
		return fmt.Errorf("%q is a reserved name in Windows", name)
	}
	return nil
}

// Exists reports whether a track with this name exists, ignoring case as
// Windows does.
func (l *Library) Exists(name string) bool {
	return slices.ContainsFunc(l.Tracks(), func(t Track) bool { return strings.EqualFold(t.Name, name) })
}

// Rename renames a track and keeps its settings.
func (l *Library) Rename(from, to string) error {
	if from == to {
		return nil
	}
	if err := ValidName(to); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	i := l.index(from)
	if i < 0 {
		return fmt.Errorf("no track called %q", from)
	}
	for j, t := range l.tracks {
		if j != i && strings.EqualFold(t.Name, to) {
			return errors.New("a track with that name already exists")
		}
	}
	if err := os.Rename(l.Path(from), l.Path(to)); err != nil {
		return err
	}
	l.tracks[i].Name = to
	if err := l.save(); err != nil {
		return err
	}
	return l.refresh()
}

// Delete removes the named tracks.
func (l *Library) Delete(names []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	var errs []error
	for _, name := range names {
		if l.index(name) < 0 {
			continue // only files the library listed can be removed
		}
		errs = append(errs, os.Remove(l.Path(name)))
	}
	errs = append(errs, l.refresh(), l.save())
	return errors.Join(errs...)
}

// Load reads a track at the mixing rate with its trim applied.
func (l *Library) Load(name string) (audio.Clip, Track, error) {
	t, ok := l.Get(name)
	if !ok {
		return audio.Clip{}, t, fmt.Errorf("no track called %q", name)
	}
	c, err := audio.ReadWAVFile(l.Path(name))
	if err != nil {
		return audio.Clip{}, t, err
	}
	return c.Slice(t.TrimStart, t.TrimEnd).Resample(audio.SampleRate), t, nil
}
