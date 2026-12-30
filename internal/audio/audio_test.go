package audio

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestWAVRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.wav")
	want := Clip{Samples: []int16{0, 100, -100, 32767, -32768}, Rate: 22050}
	if err := WriteWAVFile(p, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadWAVFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Rate != want.Rate || len(got.Samples) != len(want.Samples) || got.Samples[3] != 32767 || got.Samples[4] != -32768 {
		t.Fatalf("got %+v", got)
	}
}

func TestReadWAVStereoWithExtraChunk(t *testing.T) {
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	le(uint32(0))
	b.WriteString("WAVELIST")
	le(uint32(3))
	b.Write([]byte{1, 2, 3, 0}) // odd sized chunks are padded
	b.WriteString("fmt ")
	le(uint32(16))
	le(uint16(1))
	le(uint16(2))
	le(uint32(48000))
	le(uint32(192000))
	le(uint16(4))
	le(uint16(16))
	b.WriteString("data")
	le(uint32(8))
	le([]int16{100, 300, -50, -150})
	c, err := ReadWAV(&b)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Samples) != 2 || c.Samples[0] != 200 || c.Samples[1] != -100 {
		t.Fatalf("got %v", c.Samples)
	}
}

func TestReadWAVRejectsOtherFiles(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.wav")
	os.WriteFile(p, []byte("ID3 this is an mp3"), 0o644)
	if _, err := ReadWAVFile(p); err == nil {
		t.Fatal("expected an error")
	}
}

func TestSliceAndResample(t *testing.T) {
	c := Clip{Samples: make([]int16, 1000), Rate: 1000}
	if n := len(c.Slice(0.25, 0.75).Samples); n != 500 {
		t.Fatalf("slice: %d", n)
	}
	if n := len(c.Slice(0.5, 0).Samples); n != 500 {
		t.Fatalf("slice to end: %d", n)
	}
	if n := len(c.Slice(2, 3).Samples); n != 0 {
		t.Fatalf("slice past end: %d", n)
	}
	if n := len(c.Resample(48000).Samples); n != 48000 {
		t.Fatalf("resample: %d", n)
	}
}

func TestMixerPlayAndMic(t *testing.T) {
	m := NewMixer()
	out := make([]int16, 4)

	m.PushMic([]int16{10, 10, 10, 10})
	m.Fill(out)
	if out[0] != 10 {
		t.Fatalf("idle mic should pass through: %v", out)
	}

	m.Play([]int16{1000, 1000}, 100, 1)
	m.PushMic([]int16{10, 10, 10, 10})
	m.Fill(out)
	if out[0] != 0 || out[1] != 1000 || out[2] != 1000 || out[3] != 0 {
		t.Fatalf("delay, track, then silence with the mic muted: %v", out)
	}
	m.PushMic([]int16{10, 10, 10, 10})
	m.Fill(out)
	if out[0] != 0 {
		t.Fatalf("mic must stay muted until stop: %v", out)
	}

	m.Stop()
	m.SetMicMode(MicDuck)
	m.PushMic([]int16{100, 100, 100, 100})
	m.Fill(out)
	if out[0] != 100 {
		t.Fatalf("after stop: %v", out)
	}
	m.Play(nil, 100, 0)
	m.PushMic([]int16{100, 100, 100, 100})
	m.Fill(out)
	if out[0] != 25 {
		t.Fatalf("ducked: %v", out)
	}
}

func TestMixerClipsAndBoundsMicLatency(t *testing.T) {
	m := NewMixer()
	m.Play([]int16{30000, -30000}, 200, 0)
	out := make([]int16, 2)
	m.Fill(out)
	if out[0] != 32767 || out[1] != -32768 {
		t.Fatalf("got %v", out)
	}
	m.Stop()
	for range 100 {
		m.PushMic(make([]int16, 480))
	}
	if len(m.mic) > micMax {
		t.Fatalf("mic buffer grew to %d", len(m.mic))
	}
}

func TestGainMatchesSLAM(t *testing.T) {
	if Gain(100) != 1 || Gain(50) != 0.015625 || Gain(200) != 64 {
		t.Fatal(Gain(100), Gain(50), Gain(200))
	}
}
