package audio

import (
	"math"
	"testing"
)

func TestResampleLengthAndLevel(t *testing.T) {
	const inRate, outRate = 48000, 16000
	in := make([]float32, inRate) // one second
	for i := range in {
		in[i] = 0.5 * float32(math.Sin(2*math.Pi*440*float64(i)/inRate))
	}
	out := Resample(in, inRate, outRate)
	if len(out) != outRate {
		t.Fatalf("got %d samples, want %d", len(out), outRate)
	}
	r := RMS(out)
	if r < 0.25 || r > 0.4 {
		t.Fatalf("RMS %.3f after resampling", r)
	}
}

func TestTrimSilence(t *testing.T) {
	const rate = 16000
	in := make([]float32, rate*2)
	for i := rate / 2; i < rate; i++ {
		in[i] = 0.3 * float32(math.Sin(2*math.Pi*300*float64(i)/rate))
	}
	out := Trim(in, rate)
	if len(out) >= len(in) {
		t.Fatalf("trimmed %d of %d samples", len(out), len(in))
	}
	if len(out) < rate/4 || len(out) > rate {
		t.Fatalf("trim left %d samples", len(out))
	}
	if RMS(out) < 0.1 {
		t.Fatalf("trim cut the tone, rms %.3f", RMS(out))
	}
}
