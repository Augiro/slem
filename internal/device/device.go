// Package device talks to the sound devices through miniaudio (WASAPI on
// Windows).
package device

import (
	"errors"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/gen2brain/malgo"

	"github.com/Augiro/slem/internal/audio"
)

// Info describes a playback or capture device.
type Info struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// Stream is a running device.
type Stream interface {
	Alive() bool
	Close()
}

// Backend opens sound devices.
type Backend struct {
	mu  sync.Mutex
	ctx *malgo.AllocatedContext
}

// New initialises the audio system.
func New() (*Backend, error) {
	ctx, err := malgo.InitContext(nil, malgo.ContextConfig{}, nil)
	if err != nil {
		return nil, err
	}
	return &Backend{ctx: ctx}, nil
}

// Close releases the audio system. Streams must be closed first.
func (b *Backend) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ctx != nil {
		_ = b.ctx.Uninit()
		b.ctx.Free()
		b.ctx = nil
	}
}

// Devices lists the current playback and capture devices.
func (b *Backend) Devices() (playback, capture []Info, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := func(kind malgo.DeviceType) ([]Info, error) {
		raw, err := b.ctx.Devices(kind)
		if err != nil {
			return nil, err
		}
		out := make([]Info, len(raw))
		for i := range raw {
			out[i] = Info{ID: raw[i].ID.String(), Name: raw[i].Name(), Default: raw[i].IsDefault != 0}
		}
		return out, nil
	}
	if playback, err = list(malgo.Playback); err != nil {
		return nil, nil, err
	}
	capture, err = list(malgo.Capture)
	return playback, capture, err
}

type stream struct {
	dev     *malgo.Device
	stopped atomic.Bool
}

func (s *stream) Alive() bool { return !s.stopped.Load() }
func (s *stream) Close()      { s.dev.Uninit() }

// OpenPlayback starts a mono output. fill is called on the audio thread. An
// empty id means the default device.
func (b *Backend) OpenPlayback(id string, fill func([]int16)) (Stream, error) {
	return b.open(malgo.Playback, id, func(out, _ []byte, _ uint32) { fill(samples(out)) })
}

// OpenCapture starts a mono input. consume is called on the audio thread.
func (b *Backend) OpenCapture(id string, consume func([]int16)) (Stream, error) {
	return b.open(malgo.Capture, id, func(_, in []byte, _ uint32) { consume(samples(in)) })
}

func samples(b []byte) []int16 {
	if len(b) < 2 {
		return nil
	}
	return unsafe.Slice((*int16)(unsafe.Pointer(&b[0])), len(b)/2)
}

func (b *Backend) open(kind malgo.DeviceType, id string, data malgo.DataProc) (Stream, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ctx == nil {
		return nil, errors.New("audio system is closed")
	}

	cfg := malgo.DefaultDeviceConfig(kind)
	cfg.SampleRate = audio.SampleRate
	cfg.PeriodSizeInMilliseconds = 10
	sub := &cfg.Playback
	if kind == malgo.Capture {
		sub = &cfg.Capture
	}
	sub.Format = malgo.FormatS16
	sub.Channels = 1

	if id != "" {
		devID, err := malgo.ParseDeviceID(id)
		if err != nil {
			return nil, err
		}
		ptr := devID.Pointer() // C memory, freed once the device is open
		defer free(ptr)
		sub.DeviceID = ptr
	}

	s := &stream{}
	dev, err := malgo.InitDevice(b.ctx.Context, cfg, malgo.DeviceCallbacks{
		Data: data,
		Stop: func() { s.stopped.Store(true) },
	})
	if err != nil {
		return nil, err
	}
	s.dev = dev
	if err := dev.Start(); err != nil {
		dev.Uninit()
		return nil, err
	}
	return s, nil
}
