// Command slemprobe answers the questions that can only be answered on a real
// Windows PC with the game: does the game hear SLEM, how good does it sound,
// which microphone setting applies and how long does the play key take.
package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/Augiro/slem/internal/app"
	"github.com/Augiro/slem/internal/audio"
	"github.com/Augiro/slem/internal/device"
)

const testTrack = "slemtest"

// testSound is five rising beeps, so a clipped start can be counted, then a
// short tune to judge quality by.
func testSound() audio.Clip {
	var out []int16
	note := func(freq, seconds float64, harmonics int) {
		n := int(seconds * audio.SampleRate)
		for i := range n {
			t := float64(i) / audio.SampleRate
			env := math.Min(1, math.Min(t/0.005, (seconds-t)/0.02))
			v := 0.0
			for h := 1; h <= harmonics; h++ {
				v += math.Sin(2*math.Pi*freq*float64(h)*t) / float64(h)
			}
			out = append(out, int16(9000*env*v))
		}
	}
	rest := func(seconds float64) { out = append(out, make([]int16, int(seconds*audio.SampleRate))...) }
	for _, f := range []float64{440, 554, 659, 880, 1109} {
		note(f, 0.1, 1)
		rest(0.1)
	}
	rest(0.5)
	for range 2 {
		for _, f := range []float64{262, 330, 392, 523, 392, 330, 349, 440, 523, 698, 523, 440} {
			note(f, 0.22, 5)
		}
	}
	return audio.Clip{Samples: out, Rate: audio.SampleRate}
}

func wait(a *app.App) {
	for a.State().Busy != nil {
		time.Sleep(100 * time.Millisecond)
	}
}

func run(out io.Writer, logger *log.Logger) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := os.MkdirTemp("", "slemprobe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(data)
	lib := filepath.Join(data, "library", "tf2")
	if err := os.MkdirAll(lib, 0o755); err != nil {
		return err
	}
	if err := audio.WriteWAVFile(filepath.Join(lib, testTrack+".wav"), testSound()); err != nil {
		return err
	}

	au, err := device.New()
	if err != nil {
		return err
	}
	defer au.Close()
	a, err := app.New(app.Options{DataDir: data, ExeDir: filepath.Dir(exe), Audio: au, Log: logger})
	if err != nil {
		return err
	}
	defer a.Close()
	a.Run()

	d := a.State().Devices
	fmt.Fprintln(out, "Playback devices:")
	for _, p := range d.Playback {
		fmt.Fprintf(out, "  %s (default: %v)\n", p.Name, p.Default)
	}
	fmt.Fprintln(out, "Recording devices:")
	for _, c := range d.Capture {
		fmt.Fprintf(out, "  %s (default: %v)\n", c.Name, c.Default)
	}
	fmt.Fprintf(out, "VB-CABLE installed: %v\nPlaying into: %q\nMicrophone: %q\n", d.CableInstalled, d.Output, d.Mic)
	for _, w := range d.Warnings {
		fmt.Fprintln(out, "WARNING:", w)
	}

	if d.CableInstalled {
		if err := a.TestCable(); err != nil {
			return err
		}
		wait(a)
	}

	// A song dragged onto the exe becomes a second track.
	if len(os.Args) > 1 {
		if err := a.Import(os.Args[1:]); err != nil {
			return err
		}
		wait(a)
	}

	if err := a.Start(); err != nil {
		return err
	}
	if err := a.Load(testTrack); err != nil {
		return err
	}

	stop := make(chan struct{})
	go timeKeyPresses(a, a.Settings().PlayKey, logger, stop)
	defer close(stop)

	fmt.Fprintf(out, `
Now, in Team Fortress 2:
  1. Join a server (your own is fine) and open the console.
  2. Type: exec slam
  3. Press %s. You should hear five rising beeps and a tune. Press %s again to stop.
  4. Type "list" to see the tracks, and a number to load another one.

Press Enter here when you are done.
`, a.Settings().PlayKey, a.Settings().PlayKey)
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	return nil
}

func main() {
	out := io.Writer(os.Stdout)
	if exe, err := os.Executable(); err == nil {
		f, err := os.Create(filepath.Join(filepath.Dir(exe), "slemprobe.log"))
		if err == nil {
			defer f.Close()
			out = io.MultiWriter(os.Stdout, f)
		}
	}
	logger := log.New(out, "", log.Ltime|log.Lmicroseconds)
	if err := run(out, logger); err != nil {
		fmt.Fprintln(out, "ERROR:", err)
		fmt.Println("Press Enter to close.")
		_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
		os.Exit(1)
	}
}
