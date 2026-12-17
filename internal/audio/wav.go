package audio

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

// WAVWriter appends 16-bit mono samples and patches the header on Close.
type WAVWriter struct {
	f      *os.File
	rate   int
	frames int64
	closed bool
}

// NewWAVWriter creates a 16-bit PCM mono WAV at path.
func NewWAVWriter(path string, rate int) (*WAVWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}
	w := &WAVWriter{f: f, rate: rate}
	if err := w.header(0); err != nil {
		f.Close()
		return nil, err
	}
	return w, nil
}

func (w *WAVWriter) header(dataSize int64) error {
	if _, err := w.f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	var h [44]byte
	copy(h[0:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+dataSize))
	copy(h[8:], "WAVE")
	copy(h[12:], "fmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1) // PCM
	binary.LittleEndian.PutUint16(h[22:], 1) // mono
	binary.LittleEndian.PutUint32(h[24:], uint32(w.rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(w.rate*2))
	binary.LittleEndian.PutUint16(h[32:], 2)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(dataSize))
	if _, err := w.f.Write(h[:]); err != nil {
		return err
	}
	_, err := w.f.Seek(0, io.SeekEnd)
	return err
}

// Write appends samples.
func (w *WAVWriter) Write(samples []float32) error {
	if w.closed || len(samples) == 0 {
		return nil
	}
	buf := make([]byte, len(samples)*2)
	for i, s := range samples {
		v := s
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		binary.LittleEndian.PutUint16(buf[i*2:], uint16(int16(math.Round(float64(v)*32767))))
	}
	if _, err := w.f.Write(buf); err != nil {
		return err
	}
	w.frames += int64(len(samples))
	return nil
}

// Close patches the sizes and closes the file.
func (w *WAVWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if err := w.header(w.frames * 2); err != nil {
		w.f.Close()
		return err
	}
	return w.f.Close()
}

// ReadWAV reads a PCM16 or float32 WAV into mono float32 samples.
func ReadWAV(path string) ([]float32, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, 0, err
	}
	if len(data) < 44 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, 0, fmt.Errorf("not a WAV file")
	}
	var (
		rate     int
		channels int
		format   uint16
		bits     uint16
		pcm      []byte
	)
	for i := 12; i+8 <= len(data); {
		id := string(data[i : i+4])
		size := int(binary.LittleEndian.Uint32(data[i+4:]))
		body := i + 8
		if body+size > len(data) {
			size = len(data) - body
		}
		switch id {
		case "fmt ":
			if size >= 16 {
				format = binary.LittleEndian.Uint16(data[body:])
				channels = int(binary.LittleEndian.Uint16(data[body+2:]))
				rate = int(binary.LittleEndian.Uint32(data[body+4:]))
				bits = binary.LittleEndian.Uint16(data[body+14:])
			}
		case "data":
			pcm = data[body : body+size]
		}
		i = body + size
		if size%2 == 1 {
			i++
		}
	}
	if rate == 0 || channels == 0 || len(pcm) == 0 {
		return nil, 0, fmt.Errorf("WAV has no audio")
	}
	bps := int(bits) / 8
	if bps < 1 {
		bps = 2
	}
	n := len(pcm) / (channels * bps)
	switch {
	case format == 3 && bits == 32:
		out := make([]float32, n)
		for i := 0; i < n; i++ {
			var sum float32
			for c := 0; c < channels; c++ {
				off := (i*channels + c) * 4
				sum += math.Float32frombits(binary.LittleEndian.Uint32(pcm[off:]))
			}
			out[i] = sum / float32(channels)
		}
		return out, rate, nil
	case format == 1 && bits == 16:
		out := make([]float32, n)
		for i := 0; i < n; i++ {
			var sum float32
			for c := 0; c < channels; c++ {
				off := (i*channels + c) * 2
				sum += float32(int16(binary.LittleEndian.Uint16(pcm[off:]))) / 32768
			}
			out[i] = sum / float32(channels)
		}
		return out, rate, nil
	case format == 1 && bits == 8:
		out := make([]float32, n)
		for i := 0; i < n; i++ {
			var sum float32
			for c := 0; c < channels; c++ {
				off := i*channels + c
				if off >= len(pcm) {
					break
				}
				sum += (float32(pcm[off]) - 128) / 128
			}
			out[i] = sum / float32(channels)
		}
		return out, rate, nil
	}
	return nil, 0, fmt.Errorf("unsupported WAV format %d/%d-bit", format, bits)
}

// MixWAV mixes two mono WAVs of the same rate with equal gain.
func MixWAV(aPath, bPath, outPath string) error {
	a, ar, err := ReadWAV(aPath)
	if err != nil {
		return err
	}
	b, br, err := ReadWAV(bPath)
	if err != nil {
		return err
	}
	if ar != br {
		b = Resample(b, br, ar)
	}
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	w, err := NewWAVWriter(outPath, ar)
	if err != nil {
		return err
	}
	block := 16000
	buf := make([]float32, 0, block)
	for i := 0; i < n; i++ {
		var s float32
		if i < len(a) {
			s += a[i]
		}
		if i < len(b) {
			s += b[i]
		}
		buf = append(buf, s*0.7)
		if len(buf) == block {
			if err := w.Write(buf); err != nil {
				w.Close()
				return err
			}
			buf = buf[:0]
		}
	}
	if len(buf) > 0 {
		if err := w.Write(buf); err != nil {
			w.Close()
			return err
		}
	}
	return w.Close()
}
