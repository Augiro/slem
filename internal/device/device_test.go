package device

import (
	"os"
	"sync/atomic"
	"testing"
	"time"
)

// Opens real devices, so it only runs when asked. It plays silence.
func TestPlaybackByID(t *testing.T) {
	if os.Getenv("SLEM_AUDIO_TEST") == "" {
		t.Skip("set SLEM_AUDIO_TEST=1 to use the sound card")
	}
	b, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	playback, capture, err := b.Devices()
	if err != nil || len(playback) == 0 {
		t.Fatal(err, "no playback devices")
	}
	t.Log(len(playback), "playback and", len(capture), "capture devices")
	for _, id := range []string{"", playback[0].ID} {
		var frames atomic.Int64
		s, err := b.OpenPlayback(id, func(out []int16) {
			clear(out)
			frames.Add(int64(len(out)))
		})
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
		if n := frames.Load(); n < 12000 || n > 48000 {
			t.Error("unexpected number of frames in half a second:", n)
		}
		if !s.Alive() {
			t.Error("stream stopped")
		}
		s.Close()
	}
}
