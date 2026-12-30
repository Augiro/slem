// Package audio holds the platform independent audio code: WAV files and mixing.
package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// SampleRate is the rate SLEM mixes and stores tracks at.
const SampleRate = 48000

// Clip is mono 16 bit PCM.
type Clip struct {
	Samples []int16
	Rate    int
}

// Seconds returns the length of the clip.
func (c Clip) Seconds() float64 {
	if c.Rate == 0 {
		return 0
	}
	return float64(len(c.Samples)) / float64(c.Rate)
}

// Slice returns the part between start and end seconds. An end of zero or
// less means the end of the clip.
func (c Clip) Slice(start, end float64) Clip {
	n := len(c.Samples)
	at := func(sec float64) int {
		i := int(sec*float64(c.Rate) + 0.5)
		return min(max(i, 0), n)
	}
	from, to := at(start), n
	if end > 0 {
		to = at(end)
	}
	if to < from {
		to = from
	}
	return Clip{Samples: c.Samples[from:to], Rate: c.Rate}
}

// Resample converts the clip to rate using linear interpolation. Imported
// files are already converted by ffmpeg, so this only matters for WAV files
// copied straight into the library, such as SLAM's.
func (c Clip) Resample(rate int) Clip {
	if c.Rate == rate || c.Rate <= 0 || len(c.Samples) == 0 {
		return Clip{Samples: c.Samples, Rate: rate}
	}
	n := int(int64(len(c.Samples)) * int64(rate) / int64(c.Rate))
	out := make([]int16, n)
	step := float64(c.Rate) / float64(rate)
	for i := range out {
		pos := float64(i) * step
		j := int(pos)
		frac := pos - float64(j)
		a := float64(c.Samples[min(j, len(c.Samples)-1)])
		b := float64(c.Samples[min(j+1, len(c.Samples)-1)])
		out[i] = int16(a + (b-a)*frac)
	}
	return Clip{Samples: out, Rate: rate}
}

const (
	formatPCM        = 1
	formatExtensible = 0xFFFE
	maxWAVBytes      = 512 << 20
)

// ReadWAVFile reads a 16 bit PCM WAV file and mixes it down to mono.
func ReadWAVFile(path string) (Clip, error) {
	f, err := os.Open(path)
	if err != nil {
		return Clip{}, err
	}
	defer f.Close()
	c, err := ReadWAV(f)
	if err != nil {
		return Clip{}, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

// ReadWAV reads a 16 bit PCM WAV stream and mixes it down to mono.
func ReadWAV(r io.Reader) (Clip, error) {
	var riff [12]byte
	if _, err := io.ReadFull(r, riff[:]); err != nil {
		return Clip{}, errors.New("not a WAV file")
	}
	if string(riff[0:4]) != "RIFF" || string(riff[8:12]) != "WAVE" {
		return Clip{}, errors.New("not a WAV file")
	}

	var channels, rate int
	for {
		var head [8]byte
		if _, err := io.ReadFull(r, head[:]); err != nil {
			return Clip{}, errors.New("WAV file has no audio data")
		}
		id := string(head[0:4])
		size := int64(binary.LittleEndian.Uint32(head[4:8]))

		switch id {
		case "fmt ":
			if size < 16 || size > 1024 {
				return Clip{}, errors.New("bad WAV format chunk")
			}
			b := make([]byte, size+size%2)
			if _, err := io.ReadFull(r, b); err != nil {
				return Clip{}, errors.New("truncated WAV file")
			}
			format := binary.LittleEndian.Uint16(b[0:2])
			channels = int(binary.LittleEndian.Uint16(b[2:4]))
			rate = int(binary.LittleEndian.Uint32(b[4:8]))
			bits := binary.LittleEndian.Uint16(b[14:16])
			if (format != formatPCM && format != formatExtensible) || bits != 16 {
				return Clip{}, errors.New("only 16 bit PCM WAV files are supported")
			}
			if channels < 1 || channels > 16 || rate < 4000 || rate > 384000 {
				return Clip{}, errors.New("unsupported WAV channel count or sample rate")
			}
		case "data":
			if channels == 0 {
				return Clip{}, errors.New("WAV data before format")
			}
			// Some writers leave a bogus size when streaming, so read what is there.
			data, err := io.ReadAll(io.LimitReader(r, min(size, maxWAVBytes)))
			if err != nil {
				return Clip{}, err
			}
			return Clip{Samples: downmix(data, channels), Rate: rate}, nil
		default:
			if _, err := io.CopyN(io.Discard, r, size+size%2); err != nil {
				return Clip{}, errors.New("truncated WAV file")
			}
		}
	}
}

func downmix(data []byte, channels int) []int16 {
	frames := len(data) / (2 * channels)
	out := make([]int16, frames)
	for i := range out {
		sum := 0
		for ch := range channels {
			sum += int(int16(binary.LittleEndian.Uint16(data[(i*channels+ch)*2:])))
		}
		out[i] = int16(sum / channels)
	}
	return out
}

// WriteWAVFile writes the clip as a mono 16 bit PCM WAV file.
func WriteWAVFile(path string, c Clip) error {
	size := len(c.Samples) * 2
	b := make([]byte, 44+size)
	le := binary.LittleEndian
	copy(b[0:], "RIFF")
	le.PutUint32(b[4:], uint32(36+size))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)
	le.PutUint16(b[20:], formatPCM)
	le.PutUint16(b[22:], 1)
	le.PutUint32(b[24:], uint32(c.Rate))
	le.PutUint32(b[28:], uint32(c.Rate*2))
	le.PutUint16(b[32:], 2)
	le.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(size))
	for i, s := range c.Samples {
		le.PutUint16(b[44+i*2:], uint16(s))
	}
	return os.WriteFile(path, b, 0o644)
}

// Peaks reduces the clip to n values between 0 and 1 for drawing a waveform.
func Peaks(c Clip, n int) []float64 {
	out := make([]float64, n)
	total := len(c.Samples)
	if total == 0 {
		return out
	}
	for i := range out {
		from := i * total / n
		to := max((i+1)*total/n, from+1)
		peak := 0
		for _, s := range c.Samples[from:min(to, total)] {
			v := int(s)
			peak = max(peak, v, -v)
		}
		out[i] = float64(peak) / 32768
	}
	return out
}
