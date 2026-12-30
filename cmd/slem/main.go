// Command slem is the SLEM app.
package main

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Augiro/slem/internal/app"
	"github.com/Augiro/slem/internal/device"
	"github.com/Augiro/slem/internal/web"
)

var version = "dev" // set by the build

// host gives the page native dialogs.
type host struct{ app *application.App }

func (h host) PickFiles(extensions []string) ([]string, error) {
	pattern := ""
	for _, e := range extensions {
		pattern += "*." + e + ";"
	}
	paths, err := h.app.Dialog.OpenFile().
		SetTitle("Import tracks").
		AddFilter("Audio and video", pattern[:len(pattern)-1]).
		AddFilter("All files", "*.*").
		PromptForMultipleSelection()
	return paths, unlessCancelled(err)
}

func (h host) PickFolder(title string) (string, error) {
	dir, err := h.app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	return dir, unlessCancelled(err)
}

// unlessCancelled treats closing a file dialog as choosing nothing. Wails
// keeps its error for that in an internal package, so match the text.
func unlessCancelled(err error) error {
	if err != nil && strings.Contains(err.Error(), "cancelled by user") {
		return nil
	}
	return err
}

func (h host) OpenURL(u string) error { return h.app.Browser.OpenURL(u) }

// dataDir is next to the exe if the user made a "data" folder there, and in
// the user's profile otherwise.
func dataDir(exeDir string) (string, error) {
	portable := filepath.Join(exeDir, "data")
	if st, err := os.Stat(portable); err == nil && st.IsDir() {
		return portable, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "SLEM"), nil
}

func openLog(path string) io.Writer {
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if st, err := os.Stat(path); err == nil && st.Size() > 1<<20 {
		flags = os.O_CREATE | os.O_WRONLY | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		return io.Discard
	}
	return f
}

func main() {
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	exeDir := filepath.Dir(exe)
	data, err := dataDir(exeDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(data, 0o755); err != nil {
		log.Fatal(err)
	}

	var (
		core     *app.App
		window   *application.WebviewWindow
		handler  atomic.Value
		quitting = func() {}
	)
	show := func() {
		if window != nil {
			window.Show()
			window.UnMinimise()
			window.Focus()
		}
	}

	// The single instance check happens inside New, so a second copy exits
	// before it can touch the log, the devices or the game configs.
	ui := application.New(application.Options{
		Name:        "SLEM",
		Description: "Source Live Emulated Mixer",
		Assets:      application.AssetOptions{Handler: assetHandler(&handler)},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "com.github.augiro.slem",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { show() },
		},
		OnShutdown: func() { quitting() },
	})

	logger := log.New(openLog(filepath.Join(data, "slem.log")), "", log.LstdFlags|log.Lmicroseconds)
	logger.Printf("SLEM %s starting", version)

	var audioDevices app.Audio
	backend, err := device.New()
	if err != nil {
		logger.Printf("audio: %v", err)
	} else {
		audioDevices = backend
	}

	core, err = app.New(app.Options{DataDir: data, ExeDir: exeDir, Audio: audioDevices, Log: logger})
	if err != nil {
		logger.Printf("start: %v", err)
		ui.Dialog.Error().SetTitle("SLEM").SetMessage(err.Error()).Show()
		log.Fatal(err)
	}
	handler.Store(web.Handler(core, host{ui}, web.Info{Version: version, DataDir: data}))
	quitting = func() {
		core.Close()
		if backend != nil {
			backend.Close()
		}
		logger.Print("closed")
	}

	settings := core.Settings()
	startState := application.WindowStateNormal
	if settings.StartMinimized && !settings.MinimizeToTray {
		startState = application.WindowStateMinimised
	}
	window = ui.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "SLEM",
		Width:          900,
		Height:         620,
		MinWidth:       640,
		MinHeight:      420,
		URL:            "/",
		EnableFileDrop: true,
		StartState:     startState,
		Hidden:         settings.StartMinimized && settings.MinimizeToTray,
	})
	window.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { ui.Quit() })
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		if err := core.Import(e.Context().DroppedFiles()); err != nil {
			logger.Print(err)
		}
	})
	window.OnWindowEvent(events.Common.WindowMinimise, func(*application.WindowEvent) {
		if core.Settings().MinimizeToTray {
			window.Hide()
		}
	})

	tray := ui.SystemTray.New()
	tray.SetIcon(trayIcon())
	tray.SetTooltip("SLEM")
	menu := ui.NewMenu()
	menu.Add("Open").OnClick(func(*application.Context) { show() })
	menu.Add("Start / Stop").OnClick(func(*application.Context) {
		if core.State().Running {
			core.Stop()
		} else if err := core.Start(); err != nil {
			show()
			ui.Dialog.Error().SetTitle("SLEM").SetMessage(err.Error()).Show()
		}
	})
	menu.AddSeparator()
	menu.Add("Exit").OnClick(func(*application.Context) { ui.Quit() })
	tray.SetMenu(menu)
	tray.OnClick(show)
	tray.OnDoubleClick(show)

	core.Run()
	if err := ui.Run(); err != nil {
		logger.Printf("window: %v", err)
		quitting()
		log.Fatal(err)
	}
}
