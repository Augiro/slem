package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Augiro/slem/internal/cable"
	"github.com/Augiro/slem/internal/game"
	"github.com/Augiro/slem/internal/library"
	"github.com/Augiro/slem/internal/media"
)

func (a *App) youtube() media.YouTube {
	return media.YouTube{Dir: filepath.Join(a.opt.DataDir, "tools")}
}

// job runs work in the background, one at a time.
func (a *App) job(label string, total int, work func(ctx context.Context, step func()) (string, error)) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.busy != nil {
		return errors.New("wait for the current task to finish")
	}
	a.busy = &Busy{Label: label, Total: total}
	step := func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.busy.Done++
	}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		msg, err := work(a.ctx, step)
		a.mu.Lock()
		a.busy = nil
		a.mu.Unlock()
		switch {
		case err != nil:
			a.say(err.Error(), true)
		case msg != "":
			a.say(msg, false)
		}
	}()
	return nil
}

// convertInto adds one file to the library.
func (a *App) convertInto(ctx context.Context, lib *library.Library, src string) error {
	ffmpeg, err := media.FindFFmpeg(a.opt.ExeDir, a.opt.DataDir)
	if err != nil {
		return err
	}
	name := strings.TrimRight(strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)), " .")
	if err := library.ValidName(name); err != nil {
		return err
	}
	if lib.Exists(name) {
		return fmt.Errorf("a track called %s already exists", name)
	}
	if err := media.Convert(ctx, ffmpeg, src, lib.Path(name)); err != nil {
		return err
	}
	return lib.Refresh()
}

// Import converts files into the current library.
func (a *App) Import(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	lib := a.library()
	return a.job("Importing", len(paths), func(ctx context.Context, step func()) (string, error) {
		var failed []string
		var first error
		for _, p := range paths {
			if err := a.convertInto(ctx, lib, p); err != nil {
				a.log.Printf("import %s: %v", p, err)
				failed = append(failed, filepath.Base(p))
				if first == nil {
					first = err
				}
			}
			step()
		}
		a.libraryChanged()
		if len(failed) > 0 {
			return "", fmt.Errorf("imported %d of %d. Failed: %s. %v", len(paths)-len(failed), len(paths), strings.Join(failed, ", "), first)
		}
		return fmt.Sprintf("Imported %d track(s).", len(paths)), nil
	})
}

// ImportSLAM copies the library of an existing SLAM install.
func (a *App) ImportSLAM(dir string) error {
	lib, g := a.library(), game.ByKey(a.Settings().Game)
	return a.job("Importing from SLAM", 0, func(context.Context, func()) (string, error) {
		from, err := library.SLAMFolder(dir, g)
		if err != nil {
			return "", err
		}
		res, err := lib.ImportSLAM(from)
		a.libraryChanged()
		if err != nil {
			return "", err
		}
		msg := fmt.Sprintf("Imported %d track(s) from SLAM.", res.Imported)
		if len(res.Skipped) > 0 {
			msg += " Skipped (already there or unreadable): " + strings.Join(res.Skipped, ", ")
		}
		return msg, nil
	})
}

// ImportYouTube downloads and converts a video's audio, fetching the tools
// first if they are missing.
func (a *App) ImportYouTube(link string) error {
	if _, err := media.CheckURL(link); err != nil {
		return err
	}
	lib, yt := a.library(), a.youtube()
	return a.job("Downloading from YouTube", 0, func(ctx context.Context, _ func()) (string, error) {
		if !yt.Installed() {
			if err := yt.Install(ctx); err != nil {
				return "", fmt.Errorf("could not get the YouTube tools: %w", err)
			}
		}
		tmp := filepath.Join(a.opt.DataDir, "tmp")
		if err := os.MkdirAll(tmp, 0o755); err != nil {
			return "", err
		}
		dir, err := os.MkdirTemp(tmp, "yt-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		file, err := yt.Download(ctx, link, dir)
		if err != nil {
			return "", err
		}
		if err := a.convertInto(ctx, lib, file); err != nil {
			return "", err
		}
		a.libraryChanged()
		return "Imported from YouTube.", nil
	})
}

// UpdateYouTube downloads the latest yt-dlp and Deno. YouTube changes often,
// so this is the first thing to try when downloads stop working.
func (a *App) UpdateYouTube() error {
	yt := a.youtube()
	return a.job("Updating YouTube tools", 0, func(ctx context.Context, _ func()) (string, error) {
		return "The YouTube tools are up to date.", yt.Install(ctx)
	})
}

// InstallCable downloads VB-CABLE and starts VB-Audio's installer.
func (a *App) InstallCable() error {
	// VB-Audio's installer would offer to remove the driver instead.
	if a.deviceState().CableInstalled {
		return errors.New("VB-CABLE is already installed")
	}
	return a.job("Getting VB-CABLE", 0, func(ctx context.Context, _ func()) (string, error) {
		if err := cable.Install(ctx, filepath.Join(a.opt.DataDir, "tmp")); err != nil {
			return "", err
		}
		return "Click Install Driver in the VB-Audio window, then restart your PC.", nil
	})
}

// TestCable checks that sound travels through the virtual cable.
func (a *App) TestCable() error {
	return a.job("Testing the cable", 0, func(ctx context.Context, _ func()) (string, error) {
		return a.checkCable(ctx)
	})
}
