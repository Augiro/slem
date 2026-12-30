package audio

import (
	"math"
	"sync"
)

// MicMode says what happens to the real microphone while a track is on.
type MicMode string

const (
	MicMute MicMode = "mute"
	MicDuck MicMode = "duck"
	MicKeep MicMode = "keep"
)

const (
	duckGain = 0.25
	// The mic buffer is trimmed back to micTarget once it grows past micMax,
	// which keeps latency bounded when the capture clock runs fast.
	micTarget = SampleRate * 30 / 1000
	micMax    = SampleRate * 120 / 1000
)

// Gain converts a SLAM volume (0 to 200, 100 is unchanged) to a multiplier.
// The sixth power matches SLAM so imported libraries sound the same.
func Gain(volume int) float64 {
	return math.Pow(float64(volume)/100, 6)
}

// Mixer combines the playing track with the microphone. Fill and PushMic are
// called from the audio threads.
type Mixer struct {
	mu      sync.Mutex
	track   []int16
	pos     int
	delay   int
	gain    float64
	active  bool
	micMode MicMode
	mic     []int16
}

// NewMixer returns an idle mixer.
func NewMixer() *Mixer {
	return &Mixer{micMode: MicMute}
}

// Play starts the samples after delay samples of silence. The mixer stays
// active, and the mic muted or ducked, until Stop is called, because the game
// keeps transmitting after the track has ended.
func (m *Mixer) Play(samples []int16, volume, delay int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.track, m.pos, m.delay, m.gain, m.active = samples, 0, max(delay, 0), Gain(volume), true
}

// Stop ends playback.
func (m *Mixer) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.track, m.pos, m.delay, m.active = nil, 0, 0, false
}

// Position returns how many samples of the current track have been played.
func (m *Mixer) Position() (pos int, sounding bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.pos, m.active && m.pos < len(m.track)
}

// SetMicMode sets how the mic behaves while a track is on.
func (m *Mixer) SetMicMode(mode MicMode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.micMode = mode
}

// PushMic queues captured microphone samples.
func (m *Mixer) PushMic(in []int16) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mic = append(m.mic, in...)
	if len(m.mic) > micMax {
		m.mic = append(m.mic[:0], m.mic[len(m.mic)-micTarget:]...)
	}
}

// ClearMic drops queued microphone samples.
func (m *Mixer) ClearMic() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mic = m.mic[:0]
}

// Fill writes the next len(out) mono samples.
func (m *Mixer) Fill(out []int16) {
	m.mu.Lock()
	defer m.mu.Unlock()

	micGain := 1.0
	if m.active {
		switch m.micMode {
		case MicMute:
			micGain = 0
		case MicDuck:
			micGain = duckGain
		}
	}

	n := min(len(out), len(m.mic))
	for i := range out {
		v := 0.0
		if i < n {
			v = float64(m.mic[i]) * micGain
		}
		if m.active {
			if m.delay > 0 {
				m.delay--
			} else if m.pos < len(m.track) {
				v += float64(m.track[m.pos]) * m.gain
				m.pos++
			}
		}
		out[i] = int16(max(-32768, min(32767, v)))
	}
	m.mic = append(m.mic[:0], m.mic[n:]...)
}
