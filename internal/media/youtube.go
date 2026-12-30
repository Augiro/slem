package media

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Augiro/slem/internal/proc"
)

const (
	ytdlpBase = "https://github.com/yt-dlp/yt-dlp/releases/latest/download/"
	denoBase  = "https://github.com/denoland/deno/releases/latest/download/"
	denoZip   = "deno-x86_64-pc-windows-msvc.zip"
)

// YouTube downloads audio with yt-dlp, which needs Deno for YouTube. Both are
// fetched on request into Dir.
type YouTube struct{ Dir string }

func (y YouTube) ytdlp() string { return filepath.Join(y.Dir, exeName("yt-dlp")) }
func (y YouTube) deno() string  { return filepath.Join(y.Dir, exeName("deno")) }

// Installed reports whether both tools are present.
func (y YouTube) Installed() bool {
	for _, p := range []string{y.ytdlp(), y.deno()} {
		if _, err := os.Stat(p); err != nil {
			return false
		}
	}
	return true
}

// Install downloads the latest Windows releases and checks their published
// checksums. Running it again updates them.
func (y YouTube) Install(ctx context.Context) error {
	if err := os.MkdirAll(y.Dir, 0o755); err != nil {
		return err
	}
	sum, err := PublishedSum(ctx, ytdlpBase+"SHA2-256SUMS", "yt-dlp.exe")
	if err != nil {
		return err
	}
	if err := Fetch(ctx, ytdlpBase+"yt-dlp.exe", y.ytdlp(), sum); err != nil {
		return err
	}
	sum, err = PublishedSum(ctx, denoBase+denoZip+".sha256sum", denoZip)
	if err != nil {
		return err
	}
	archive := filepath.Join(y.Dir, denoZip)
	if err := Fetch(ctx, denoBase+denoZip, archive, sum); err != nil {
		return err
	}
	defer os.Remove(archive)
	return Unzip(archive, y.Dir, func(name string) bool { return name == "deno.exe" })
}

var youtubeHosts = []string{"youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be"}

// CheckURL accepts only YouTube links.
func CheckURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil ||
		!slices.Contains(youtubeHosts, strings.ToLower(u.Host)) {
		return "", errors.New("that is not a YouTube link")
	}
	return u.String(), nil
}

// Download saves the best audio of the video into dir and returns the file.
func (y YouTube) Download(ctx context.Context, link, dir string) (string, error) {
	link, err := CheckURL(link)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, y.ytdlp(),
		"--ignore-config", "--no-playlist", "--windows-filenames", "--trim-filenames", "100",
		"--js-runtimes", "deno:"+y.deno(), "--encoding", "utf-8",
		"-f", "bestaudio/best", "-o", filepath.Join(dir, "%(title)s.%(ext)s"),
		"--no-simulate", "--print", "after_move:filepath", "--", link)
	proc.Hide(c)
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	if err := c.Run(); err != nil {
		return "", fmt.Errorf("yt-dlp failed: %s", lastLine(stderr.Bytes(), err))
	}
	file := lastLine(stdout.Bytes(), errors.New(""))
	if rel, err := filepath.Rel(dir, file); err != nil || !filepath.IsLocal(rel) {
		return "", errors.New("yt-dlp did not report a downloaded file")
	}
	return file, nil
}
