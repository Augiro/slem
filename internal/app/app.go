// Package app is SLEM's behaviour, independent of the window around it.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/config"
	"github.com/Augiro/slem/internal/device"
	"github.com/Augiro/slem/internal/game"
	"github.com/Augiro/slem/internal/library"
	"github.com/Augiro/slem/internal/steam"
)

// Audio opens sound devices. device.Backend is the real one.
type Audio interface {
	Devices() (playback, capture []device.Info, err error)
	OpenPlayback(id string, fill func([]int16)) (device.Stream, error)
	OpenCapture(id string, consume func([]int16)) (device.Stream, error)
}

// Options configure an App.
type Options struct {
	DataDir  string // settings, libraries, downloaded tools and the log
	ExeDir   string // where the bundled ffmpeg is
	Audio    Audio
	SteamDir func() string // defaults to steam.Dir
	Log      *log.Logger
}

// App is the running program.
type App struct {
	opt     Options
	log     *log.Logger
	mixer   *audio.Mixer
	preview *audio.Mixer
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup

	// lifecycle serialises Start, Stop and settings changes.
	lifecycle sync.Mutex

	mu       sync.Mutex
	settings config.Settings
	lib      *library.Library
	running  bool
	playing  bool
	cfgStale bool
	cfgDir   string
	stop     context.CancelFunc
	watching sync.WaitGroup

	loaded       string
	loadedClip   audio.Clip
	loadedVolume int

	busy     *Busy
	noticeID int
	notice   Notice

	dev devices
}

// Busy describes the background job in progress.
type Busy struct {
	Label string `json:"label"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// Notice is the latest message for the user.
type Notice struct {
	ID    int    `json:"id"`
	Text  string `json:"text"`
	Error bool   `json:"error"`
}

// New opens the settings and library.
func New(opt Options) (*App, error) {
	if opt.SteamDir == nil {
		opt.SteamDir = steam.Dir
	}
	if opt.Log == nil {
		opt.Log = log.New(os.Stderr, "", log.LstdFlags)
	}
	if err := os.MkdirAll(opt.DataDir, 0o755); err != nil {
		return nil, err
	}
	a := &App{opt: opt, log: opt.Log, mixer: audio.NewMixer(), preview: audio.NewMixer()}
	a.ctx, a.cancel = context.WithCancel(context.Background())

	s, err := config.Load(a.settingsPath())
	if err != nil {
		a.log.Printf("settings could not be read, using defaults: %v", err)
	}
	a.settings = s
	a.mixer.SetMicMode(s.MicMode)
	if a.lib, err = a.openLibrary(s.Game); err != nil {
		return nil, err
	}
	return a, nil
}

// Run opens the audio devices and keeps them open until Close.
func (a *App) Run() {
	a.refreshDevices()
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-tick.C:
				a.refreshDevices()
			}
		}
	}()
	if a.Settings().StartEnabled {
		if err := a.Start(); err != nil {
			a.say(err.Error(), true)
		}
	}
}

// Close stops everything and removes the game configs.
func (a *App) Close() {
	a.Stop()
	a.cancel()
	a.wg.Wait()
	a.closeDevices()
}

func (a *App) settingsPath() string { return filepath.Join(a.opt.DataDir, "settings.json") }

func (a *App) openLibrary(key string) (*library.Library, error) {
	return library.Open(filepath.Join(a.opt.DataDir, "library", key), game.ByKey(key))
}

// Settings returns the current settings.
func (a *App) Settings() config.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

func (a *App) library() *library.Library {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lib
}

func (a *App) say(text string, isError bool) {
	a.log.Print(text)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.noticeID++
	a.notice = Notice{ID: a.noticeID, Text: text, Error: isError}
}

// folders returns the game's cfg folder and the Steam userdata folder.
func (a *App) folders(s config.Settings) (cfgDir, userdata string, err error) {
	g := game.ByKey(s.Game)
	var libs []string
	if s.OverrideFolders {
		libs, userdata = []string{s.SteamappsDir}, s.UserdataDir
	} else {
		dir := a.opt.SteamDir()
		libs, userdata = steam.LibraryFolders(dir), steam.Userdata(dir)
	}
	for _, lib := range libs {
		if lib == "" {
			continue
		}
		dir := g.CfgDir(lib)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, userdata, nil
		}
	}
	if s.OverrideFolders {
		return "", "", fmt.Errorf("%s was not found in the steamapps folder set in Settings", g.Name)
	}
	return "", "", fmt.Errorf("%s was not found. If it is installed, set the steamapps folder in Settings", g.Name)
}

func options(s config.Settings) game.Options {
	return game.Options{
		PlayKey: s.PlayKey, RelayKey: s.RelayKey, HoldToPlay: s.HoldToPlay,
		WriteTags: s.WriteTags, Loopback: s.Loopback,
	}
}

// Start writes the game config and begins listening to the game.
func (a *App) Start() error {
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()
	return a.start()
}

func (a *App) start() error {
	a.mu.Lock()
	running, s, lib := a.running, a.settings, a.lib
	a.mu.Unlock()
	if running {
		return nil
	}
	cfgDir, userdata, err := a.folders(s)
	if err != nil {
		return err
	}
	g := game.ByKey(s.Game)
	paths := game.RelayPaths(cfgDir, userdata, g.AppID)
	for _, p := range paths {
		_ = os.Remove(p) // a stale signal from an earlier session
	}
	if err := game.WriteConfigs(cfgDir, g, lib.Entries(), options(s)); err != nil {
		return err
	}

	ctx, stop := context.WithCancel(a.ctx)
	a.mu.Lock()
	a.running, a.cfgStale, a.cfgDir, a.stop = true, false, cfgDir, stop
	loaded := a.loaded
	a.mu.Unlock()
	if loaded != "" {
		_ = game.WriteCurrentTrack(cfgDir, loaded)
	}
	a.log.Printf("started for %s, config in %s, watching %v", g.Name, cfgDir, paths)

	a.watching.Add(1)
	go func() {
		defer a.watching.Done()
		game.WatchRelay(ctx, paths, s.RelayKey, a.handle)
	}()
	return nil
}

// Stop removes the game config.
func (a *App) Stop() {
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()
	a.halt()
}

func (a *App) halt() {
	a.mu.Lock()
	running, stop, cfgDir := a.running, a.stop, a.cfgDir
	a.mu.Unlock()
	if !running {
		return
	}
	stop()
	a.watching.Wait()
	a.mixer.Stop()
	a.mu.Lock()
	a.running, a.playing, a.cfgStale = false, false, false
	a.mu.Unlock()
	if err := game.RemoveConfigs(cfgDir); err != nil {
		a.log.Printf("removing game configs: %v", err)
	}
	a.log.Print("stopped")
}

// handle runs one signal from the game.
func (a *App) handle(cmd string, written time.Time) {
	delay := time.Since(written).Milliseconds()
	switch cmd {
	case game.CmdPlay:
		a.mu.Lock()
		clip, volume, wait := a.loadedClip, a.loadedVolume, a.settings.StartDelayMs
		a.playing = true
		a.mu.Unlock()
		a.mixer.Play(clip.Samples, volume, wait*audio.SampleRate/1000)
		a.log.Printf("play (picked up %d ms after the game wrote it)", delay)
		if clip.Samples == nil {
			a.say("The play key was pressed but no track is loaded. Type a track number in the console first.", true)
		}
	case game.CmdStop:
		a.mixer.Stop()
		a.mu.Lock()
		a.playing = false
		a.mu.Unlock()
		a.log.Printf("stop (picked up %d ms after the game wrote it)", delay)
	default:
		n, err := strconv.Atoi(cmd)
		if err != nil {
			a.log.Printf("ignoring unknown signal %q", cmd)
			return
		}
		tracks := a.library().Tracks()
		if n < 1 || n > len(tracks) {
			a.log.Printf("there is no track %d", n)
			return
		}
		if err := a.Load(tracks[n-1].Name); err != nil {
			a.say(err.Error(), true)
		}
	}
}

// Load decodes a track so the play key can start it at once. A track that is
// already sounding is not interrupted.
func (a *App) Load(name string) error {
	clip, t, err := a.library().Load(name)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.loaded, a.loadedClip, a.loadedVolume = name, clip, t.Volume
	running, cfgDir := a.running, a.cfgDir
	a.mu.Unlock()
	a.log.Printf("loaded %s", name)
	if running {
		return game.WriteCurrentTrack(cfgDir, name)
	}
	return nil
}

// libraryChanged brings the loaded track and the game config up to date.
func (a *App) libraryChanged() {
	a.mu.Lock()
	loaded, running, cfgDir, s, lib := a.loaded, a.running, a.cfgDir, a.settings, a.lib
	a.mu.Unlock()
	if loaded != "" {
		if _, ok := lib.Get(loaded); ok {
			if err := a.Load(loaded); err != nil {
				a.log.Print(err)
			}
		} else {
			a.unload()
		}
	}
	if running {
		g := game.ByKey(s.Game)
		entries := lib.Entries()
		before, _ := os.ReadFile(filepath.Join(cfgDir, "slam.cfg"))
		if err := game.WriteConfigs(cfgDir, g, entries, options(s)); err != nil {
			a.say(err.Error(), true)
			return
		}
		if string(before) != game.MainConfig(g, entries, options(s)) {
			a.mu.Lock()
			a.cfgStale = true
			a.mu.Unlock()
		}
	}
}

func (a *App) unload() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.loaded, a.loadedClip, a.loadedVolume = "", audio.Clip{}, 0
}

// Refresh rescans the library folder.
func (a *App) Refresh() error {
	if err := a.library().Refresh(); err != nil {
		return err
	}
	a.libraryChanged()
	return nil
}

// Delete removes tracks.
func (a *App) Delete(names []string) error {
	err := a.library().Delete(names)
	a.libraryChanged()
	return err
}

// Rename renames a track.
func (a *App) Rename(from, to string) error {
	if err := a.library().Rename(from, to); err != nil {
		return err
	}
	a.mu.Lock()
	if a.loaded == from {
		a.loaded = to
	}
	a.mu.Unlock()
	a.libraryChanged()
	return nil
}

// SetVolume sets the volume of tracks, from 0 to 200.
func (a *App) SetVolume(names []string, volume int) error {
	if volume < 0 || volume > 200 {
		return errors.New("volume must be between 0 and 200")
	}
	err := a.library().Update(names, func(t *library.Track) { t.Volume = volume })
	a.libraryChanged()
	return err
}

// SetHotkey binds a key to a track; an empty key removes the bind.
func (a *App) SetHotkey(names []string, key string) error {
	s := a.Settings()
	if key != "" {
		if key == s.PlayKey || key == s.RelayKey {
			return fmt.Errorf("%q is already the play or relay key", key)
		}
		if len(names) != 1 {
			return errors.New("a key can only be bound to one track")
		}
	}
	var errs []error
	for _, name := range names {
		errs = append(errs, a.library().SetHotkey(name, key))
	}
	a.libraryChanged()
	return errors.Join(errs...)
}

// SetTrim sets the part of a track to play, in seconds. An end of zero means
// the end of the track.
func (a *App) SetTrim(name string, start, end float64) error {
	if start < 0 || end < 0 || (end > 0 && end <= start) {
		return errors.New("the end must be after the start")
	}
	err := a.library().Update([]string{name}, func(t *library.Track) { t.TrimStart, t.TrimEnd = start, end })
	a.libraryChanged()
	return err
}

// SaveSettings applies new settings.
func (a *App) SaveSettings(s config.Settings) error {
	a.lifecycle.Lock()
	defer a.lifecycle.Unlock()

	s.Validate()
	old := a.Settings()
	var lib *library.Library
	if s.Game != old.Game {
		var err error
		if lib, err = a.openLibrary(s.Game); err != nil {
			return err
		}
	}
	// Anything that changes where or what is watched restarts the listener.
	restart := s.Game != old.Game || s.RelayKey != old.RelayKey || s.OverrideFolders != old.OverrideFolders ||
		s.SteamappsDir != old.SteamappsDir || s.UserdataDir != old.UserdataDir
	a.mu.Lock()
	wasRunning := a.running
	a.mu.Unlock()
	if restart {
		a.halt()
	}

	a.mu.Lock()
	a.settings = s
	if lib != nil {
		a.lib = lib
		a.loaded, a.loadedClip, a.loadedVolume = "", audio.Clip{}, 0
	}
	a.mu.Unlock()
	a.mixer.SetMicMode(s.MicMode)

	err := config.Save(a.settingsPath(), s)
	if restart && wasRunning {
		err = errors.Join(err, a.start())
		a.mu.Lock()
		a.cfgStale = a.running
		a.mu.Unlock()
	} else if options(s) != options(old) {
		a.libraryChanged()
	}
	if s.OutputDevice != old.OutputDevice || s.MicDevice != old.MicDevice || s.MicEnabled != old.MicEnabled {
		a.refreshDevices()
	}
	return err
}

// Loaded returns the name of the loaded track.
func (a *App) Loaded() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.loaded
}

// Track is a track as the window shows it.
type Track struct {
	library.Track
	Number int `json:"number"`
}

// State is everything the window needs.
type State struct {
	Settings     config.Settings `json:"settings"`
	Games        []GameInfo      `json:"games"`
	Keys         []string        `json:"keys"`
	Running      bool            `json:"running"`
	Playing      bool            `json:"playing"`
	CfgStale     bool            `json:"cfgStale"`
	Loaded       string          `json:"loaded"`
	Tracks       []Track         `json:"tracks"`
	Devices      DeviceState     `json:"devices"`
	Busy         *Busy           `json:"busy"`
	Notice       Notice          `json:"notice"`
	YouTubeReady bool            `json:"youtubeReady"`
	Preview      PreviewState    `json:"preview"`
}

// GameInfo names a supported game.
type GameInfo struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// State returns a snapshot.
func (a *App) State() State {
	a.mu.Lock()
	st := State{
		Settings: a.settings, Running: a.running, Playing: a.playing, CfgStale: a.cfgStale,
		Loaded: a.loaded, Notice: a.notice, Keys: game.Keys,
	}
	if a.busy != nil {
		b := *a.busy
		st.Busy = &b
	}
	lib := a.lib
	a.mu.Unlock()

	for _, g := range game.All {
		st.Games = append(st.Games, GameInfo{g.Key, g.Name})
	}
	st.Tracks = []Track{}
	for i, t := range lib.Tracks() {
		t.Tags = slices.Clone(t.Tags)
		st.Tracks = append(st.Tracks, Track{Track: t, Number: i + 1})
	}
	st.Devices = a.deviceState()
	st.YouTubeReady = a.youtube().Installed()
	st.Preview = a.previewState()
	return st
}

// FilePath returns a track's file, or the library folder for an empty name.
func (a *App) FilePath(name string) (path string, isDir bool, err error) {
	lib := a.library()
	if name == "" {
		return lib.Dir(), true, nil
	}
	if _, ok := lib.Get(name); !ok {
		return "", false, errors.New("no such track")
	}
	return lib.Path(name), false, nil
}

// Playing reports whether the game has the play key on.
func (a *App) Playing() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.playing
}
