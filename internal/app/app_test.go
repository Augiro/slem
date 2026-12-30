package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/device"
)

// fakeAudio stands in for the sound card.
type fakeAudio struct {
	mu                sync.Mutex
	playback, capture []device.Info
	fill              func([]int16)
	mic               func([]int16)
	open              int
}

type fakeStream struct{ f *fakeAudio }

func (s fakeStream) Alive() bool { return true }
func (s fakeStream) Close() {
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	s.f.open--
}

func (f *fakeAudio) Devices() ([]device.Info, []device.Info, error) {
	return f.playback, f.capture, nil
}
func (f *fakeAudio) OpenPlayback(id string, fill func([]int16)) (device.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fill, f.open = fill, f.open+1
	return fakeStream{f}, nil
}
func (f *fakeAudio) OpenCapture(id string, consume func([]int16)) (device.Stream, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.mic, f.open = consume, f.open+1
	return fakeStream{f}, nil
}

func withCable() *fakeAudio {
	return &fakeAudio{
		playback: []device.Info{
			{ID: "1", Name: "Speakers (Realtek)", Default: true},
			{ID: "2", Name: "CABLE In 16ch (VB-Audio Virtual Cable)"},
			{ID: "3", Name: "CABLE Input (VB-Audio Virtual Cable)"},
		},
		capture: []device.Info{
			{ID: "4", Name: "CABLE Output (VB-Audio Virtual Cable)"},
			{ID: "5", Name: "Microphone (USB Headset)", Default: true},
		},
	}
}

func setup(t *testing.T, au *fakeAudio) (a *App, cfgDir, data string) {
	t.Helper()
	steamDir, data := t.TempDir(), t.TempDir()
	cfgDir = filepath.Join(steamDir, "steamapps", "common", "Team Fortress 2", "tf", "cfg")
	lib := filepath.Join(data, "library", "tf2")
	for _, d := range []string{cfgDir, lib} {
		os.MkdirAll(d, 0o755)
	}
	tone := audio.Clip{Samples: []int16{500, 500, 500, 500}, Rate: audio.SampleRate}
	audio.WriteWAVFile(filepath.Join(lib, "horn.wav"), tone)

	a, err := New(Options{DataDir: data, Audio: au, SteamDir: func() string { return steamDir }, Log: log.New(io.Discard, "", 0)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a, cfgDir, data
}

// press writes what the game writes and waits for SLEM to take it.
func press(t *testing.T, cfgDir, value string) {
	t.Helper()
	p := filepath.Join(cfgDir, "slam_relay.cfg")
	if err := os.WriteFile(p, []byte("bind \"=\" \""+value+"\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		time.Sleep(5 * time.Millisecond)
		if _, err := os.Stat(p); err != nil {
			time.Sleep(20 * time.Millisecond)
			return
		}
	}
	t.Fatal("the signal was not picked up")
}

func TestPlayThroughTheCable(t *testing.T) {
	au := withCable()
	a, cfgDir, _ := setup(t, au)
	a.Run()
	st := a.State()
	if st.Devices.Output != "CABLE Input (VB-Audio Virtual Cable)" || st.Devices.Mic != "Microphone (USB Headset)" {
		t.Fatalf("%+v", st.Devices)
	}
	if !st.Devices.CableInstalled || len(st.Devices.Warnings) != 0 {
		t.Fatalf("%+v", st.Devices)
	}
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(cfgDir, "slam.cfg")); err != nil || !strings.Contains(string(b), "alias 1 ") {
		t.Fatal(string(b), err)
	}

	press(t, cfgDir, "1")
	if a.Loaded() != "horn" {
		t.Fatal(a.Loaded())
	}
	press(t, cfgDir, "slem_on")
	out := make([]int16, 4800+4) // 100 ms of start delay, then the track
	au.mic(make([]int16, 100))
	au.fill(out)
	if out[0] != 0 || out[4799] != 0 || out[4800] != 500 || out[4803] != 500 {
		t.Fatal("track not heard after the delay", out[4796:])
	}
	if !a.State().Playing {
		t.Fatal("not playing")
	}
	press(t, cfgDir, "slem_off")
	au.mic([]int16{7, 7})
	au.fill(out[:2])
	if out[0] != 7 || a.State().Playing {
		t.Fatal("mic did not come back", out[:2])
	}

	a.Stop()
	if _, err := os.Stat(filepath.Join(cfgDir, "slam.cfg")); !os.IsNotExist(err) {
		t.Fatal("config left behind")
	}
}

func TestNoInstallOverAnExistingCable(t *testing.T) {
	a, _, _ := setup(t, withCable())
	a.Run()
	if err := a.InstallCable(); err == nil {
		t.Fatal("started the installer although the cable is there")
	}
}

func TestLibraryChangeMarksConfigStale(t *testing.T) {
	a, cfgDir, _ := setup(t, withCable())
	if err := a.Start(); err != nil {
		t.Fatal(err)
	}
	if err := a.Load("horn"); err != nil {
		t.Fatal(err)
	}
	a.SetVolume([]string{"horn"}, 120)
	if a.State().CfgStale {
		t.Fatal("volume does not change the config")
	}
	if err := a.Rename("horn", "klaxon"); err != nil {
		t.Fatal(err)
	}
	st := a.State()
	if !st.CfgStale || st.Loaded != "klaxon" {
		t.Fatalf("%+v", st)
	}
	if b, _ := os.ReadFile(filepath.Join(cfgDir, "slam.cfg")); !strings.Contains(string(b), "Loaded: klaxon") {
		t.Fatal(string(b))
	}
	if err := a.SetHotkey([]string{"klaxon"}, "X"); err == nil {
		t.Fatal("bound over the play key")
	}
}

func TestNeverFeedsTheCableBackOrPlaysOnSpeakers(t *testing.T) {
	au := withCable()
	// Windows often makes the cable the default for both after installing it.
	au.playback[0].Default, au.playback[2].Default = false, true
	au.capture[0].Default, au.capture[1].Default = true, false
	a, _, _ := setup(t, au)
	a.Run()
	st := a.State().Devices
	if st.Mic != "" || au.mic != nil || len(st.Warnings) != 2 {
		t.Fatalf("%+v", st)
	}

	none := withCable()
	none.playback, none.capture = none.playback[:1], none.capture[1:]
	b, _, _ := setup(t, none)
	b.Run()
	if none.open != 0 || b.State().Devices.CableInstalled {
		t.Fatal("opened a device without a cable", none.open)
	}
}
