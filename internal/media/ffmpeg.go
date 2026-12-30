package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/proc"
)

// Extensions are the file types offered for import.
var Extensions = []string{"mp3", "wav", "aac", "wma", "m4a", "mp4", "wmv", "avi", "m4v", "mov", "ogg", "opus", "flac", "webm", "mkv"}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// FindFFmpeg looks next to SLEM first and then on the PATH.
func FindFFmpeg(dirs ...string) (string, error) {
	name := exeName("ffmpeg")
	for _, d := range dirs {
		for _, p := range []string{filepath.Join(d, "ffmpeg", name), filepath.Join(d, name)} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	if p, err := exec.LookPath(name); err == nil && filepath.IsAbs(p) {
		return p, nil
	}
	return "", errors.New("ffmpeg was not found. Unzip the whole SLEM download, keeping its ffmpeg folder next to slem.exe")
}

// Convert turns any audio or video file into a library WAV. It never
// overwrites an existing file.
func Convert(ctx context.Context, ffmpeg, src, dst string) error {
	if _, err := os.Stat(dst); err == nil {
		return errors.New("a track with that name already exists")
	}
	// An absolute path cannot be mistaken for an option or a protocol.
	src, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, ffmpeg,
		"-hide_banner", "-loglevel", "error", "-nostdin", "-n",
		"-i", src,
		"-vn", "-map_metadata", "-1", "-ac", "1", "-ar", strconv.Itoa(audio.SampleRate),
		"-c:a", "pcm_s16le", "-flags", "bitexact", "-f", "wav", dst)
	proc.Hide(c)
	out, err := c.CombinedOutput()
	if err != nil {
		os.Remove(dst)
		return fmt.Errorf("ffmpeg could not convert %s: %s", filepath.Base(src), lastLine(out, err))
	}
	return nil
}

func lastLine(out []byte, err error) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if s := strings.TrimSpace(lines[len(lines)-1]); s != "" {
		return s
	}
	return err.Error()
}
