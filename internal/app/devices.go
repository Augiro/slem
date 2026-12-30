package app

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/cable"
	"github.com/Augiro/slem/internal/device"
)

type devices struct {
	mu    sync.Mutex // guards opening and closing streams
	out   openStream
	mic   openStream
	pre   openStream
	state DeviceState
	stMu  sync.Mutex
}

type openStream struct {
	id     string
	stream device.Stream
}

func (o *openStream) close() {
	if o.stream != nil {
		o.stream.Close()
	}
	*o = openStream{}
}

// DeviceState tells the window which devices are in use and what is wrong.
type DeviceState struct {
	Playback       []device.Info `json:"playback"`
	Capture        []device.Info `json:"capture"`
	Output         string        `json:"output"` // device SLEM plays into
	Mic            string        `json:"mic"`    // device passed through
	CableInstalled bool          `json:"cableInstalled"`
	CableOutput    string        `json:"cableOutput"` // what to pick as the game's mic
	Warnings       []string      `json:"warnings"`
}

func find(list []device.Info, match func(device.Info) bool) (device.Info, bool) {
	if i := slices.IndexFunc(list, match); i >= 0 {
		return list[i], true
	}
	return device.Info{}, false
}

// refreshDevices opens, reopens or closes streams to match the settings and
// the devices present.
func (a *App) refreshDevices() {
	s := a.Settings()
	a.dev.mu.Lock()
	defer a.dev.mu.Unlock()

	var st DeviceState
	defer func() {
		a.dev.stMu.Lock()
		a.dev.state = st
		a.dev.stMu.Unlock()
	}()
	warn := func(w string) { st.Warnings = append(st.Warnings, w) }

	if a.opt.Audio == nil {
		warn("No audio system is available.")
		return
	}
	playback, capture, err := a.opt.Audio.Devices()
	if err != nil {
		warn("Could not list sound devices: " + err.Error())
		return
	}
	st.Playback, st.Capture = playback, capture

	_, hasInput := find(playback, func(d device.Info) bool { return cable.IsInput(d.Name) })
	cableOut, hasOutput := find(capture, func(d device.Info) bool { return cable.IsOutput(d.Name) })
	st.CableInstalled, st.CableOutput = hasInput && hasOutput, cableOut.Name

	out, ok := find(playback, func(d device.Info) bool {
		if s.OutputDevice != "" {
			return d.Name == s.OutputDevice
		}
		return cable.IsInput(d.Name)
	})
	switch {
	case ok:
		st.Output = out.Name
		a.ensure(&a.dev.out, out.ID, warn, func() (device.Stream, error) {
			return a.opt.Audio.OpenPlayback(out.ID, a.mixer.Fill)
		})
	default:
		a.dev.out.close()
		if s.OutputDevice != "" {
			warn("The output device " + s.OutputDevice + " is not connected.")
		} else {
			warn("VB-CABLE is not installed, so the game cannot hear SLEM yet.")
		}
	}

	if d, ok := find(playback, func(d device.Info) bool { return d.Default }); ok && cable.IsAnyCable(d.Name) {
		warn("Windows plays all sound into " + d.Name + ". Choose your speakers or headset as the default output in Sound settings.")
	}

	mic, ok := find(capture, func(d device.Info) bool {
		if s.MicDevice != "" {
			return d.Name == s.MicDevice
		}
		return d.Default
	})
	switch {
	case !s.MicEnabled || st.Output == "":
		a.dev.mic.close()
		a.mixer.ClearMic()
	case !ok:
		a.dev.mic.close()
		warn("Your microphone was not found. Choose it in Settings.")
	case cable.IsAnyCable(mic.Name):
		a.dev.mic.close()
		warn("Choose your real microphone in Settings: " + mic.Name + " would feed the cable back into itself.")
	default:
		st.Mic = mic.Name
		a.ensure(&a.dev.mic, mic.ID, warn, func() (device.Stream, error) {
			a.mixer.ClearMic()
			return a.opt.Audio.OpenCapture(mic.ID, a.mixer.PushMic)
		})
	}

	// The preview stream only lives while something is being previewed.
	if a.dev.pre.stream != nil {
		if _, sounding := a.preview.Position(); !sounding {
			a.preview.Stop()
			a.dev.pre.close()
		}
	}
}

func (a *App) ensure(o *openStream, id string, warn func(string), open func() (device.Stream, error)) {
	if o.stream != nil && o.id == id && o.stream.Alive() {
		return
	}
	o.close()
	s, err := open()
	if err != nil {
		a.log.Printf("opening audio device: %v", err)
		warn("A sound device could not be opened: " + err.Error())
		return
	}
	o.id, o.stream = id, s
}

func (a *App) closeDevices() {
	a.dev.mu.Lock()
	defer a.dev.mu.Unlock()
	a.dev.out.close()
	a.dev.mic.close()
	a.dev.pre.close()
}

func (a *App) deviceState() DeviceState {
	a.dev.stMu.Lock()
	defer a.dev.stMu.Unlock()
	return a.dev.state
}

// PreviewState is where the preview has got to.
type PreviewState struct {
	Playing bool    `json:"playing"`
	Seconds float64 `json:"seconds"`
}

// Preview plays part of a track on the default output, not into the cable.
func (a *App) Preview(name string, start, end float64) error {
	if a.opt.Audio == nil {
		return errors.New("no audio system is available")
	}
	lib := a.library()
	t, ok := lib.Get(name)
	if !ok {
		return errors.New("no such track")
	}
	clip, err := audio.ReadWAVFile(lib.Path(name))
	if err != nil {
		return err
	}
	part := clip.Slice(start, end).Resample(audio.SampleRate)

	a.dev.mu.Lock()
	defer a.dev.mu.Unlock()
	a.dev.pre.close()
	a.preview.Play(part.Samples, t.Volume, 0)
	s, err := a.opt.Audio.OpenPlayback("", a.preview.Fill)
	if err != nil {
		a.preview.Stop()
		return err
	}
	a.dev.pre.stream = s
	return nil
}

// StopPreview ends the preview.
func (a *App) StopPreview() {
	a.dev.mu.Lock()
	defer a.dev.mu.Unlock()
	a.preview.Stop()
	a.dev.pre.close()
}

func (a *App) previewState() PreviewState {
	pos, sounding := a.preview.Position()
	return PreviewState{Playing: sounding, Seconds: float64(pos) / audio.SampleRate}
}

// Waveform is what the trim editor draws.
type Waveform struct {
	Seconds float64   `json:"seconds"`
	Peaks   []float64 `json:"peaks"`
}

// Waveform returns the untrimmed shape of a track.
func (a *App) Waveform(name string, points int) (Waveform, error) {
	lib := a.library()
	if _, ok := lib.Get(name); !ok {
		return Waveform{}, errors.New("no such track")
	}
	clip, err := audio.ReadWAVFile(lib.Path(name))
	if err != nil {
		return Waveform{}, err
	}
	return Waveform{Seconds: clip.Seconds(), Peaks: audio.Peaks(clip, min(max(points, 1), 4000))}, nil
}

// testTone is a one second 1 kHz tone.
func testTone() []int16 {
	out := make([]int16, audio.SampleRate)
	for i := range out {
		out[i] = int16(8000 * math.Sin(2*math.Pi*1000*float64(i)/audio.SampleRate))
	}
	return out
}

// checkCable plays a tone into the cable and listens at the other end.
func (a *App) checkCable(ctx context.Context) (string, error) {
	st := a.deviceState()
	out, ok := find(st.Capture, func(d device.Info) bool { return cable.IsOutput(d.Name) })
	if !ok || st.Output == "" || !cable.IsInput(st.Output) {
		return "", errors.New("this test needs VB-CABLE installed and selected as the output")
	}
	a.mu.Lock()
	playing := a.playing
	a.mu.Unlock()
	if playing {
		return "", errors.New("stop the playing track first")
	}

	var mu sync.Mutex
	peak := 0
	listen, err := a.opt.Audio.OpenCapture(out.ID, func(in []int16) {
		mu.Lock()
		defer mu.Unlock()
		for _, v := range in {
			peak = max(peak, int(v), -int(v))
		}
	})
	if err != nil {
		return "", err
	}
	defer listen.Close()

	// The mic is muted while the mixer is active, so only the tone is heard.
	a.mixer.SetMicMode(audio.MicMute)
	defer a.mixer.SetMicMode(a.Settings().MicMode)
	a.mixer.Play(testTone(), 100, audio.SampleRate/5)
	defer a.mixer.Stop()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(1500 * time.Millisecond):
	}

	mu.Lock()
	defer mu.Unlock()
	if peak < 500 {
		return "", errors.New("the test tone did not come out of " + out.Name + ". Restart the PC if VB-CABLE was just installed")
	}
	return "The cable works: a test tone went in and came out of " + out.Name + ".", nil
}
