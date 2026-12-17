// Package audio holds the sample helpers shared by capture and speech:
// resampling, downmixing, levels and the session WAV.
package audio

import (
	"math"
	"time"
)

const resampleTaps = 32

// Resample converts mono float32 samples from inRate to outRate with a
// windowed-sinc filter. Rates may be equal, in which case it returns the
// input unchanged.
func Resample(in []float32, inRate, outRate int) []float32 {
	if len(in) == 0 || inRate <= 0 || outRate <= 0 || inRate == outRate {
		return in
	}
	ratio := float64(outRate) / float64(inRate)
	n := int(math.Round(float64(len(in)) * ratio))
	out := make([]float32, n)

	// Cutoff in cycles per input sample, below the lower Nyquist.
	cut := 0.5
	if ratio < 1 {
		cut = 0.5 * ratio
	}
	taps := resampleTaps
	if ratio < 1 {
		// Widen the filter as the rate falls to keep the transition band
		// narrow, but keep the cost bounded.
		taps = int(float64(taps) / ratio)
		if taps > 128 {
			taps = 128
		}
	}
	half := taps / 2
	win := make([]float64, taps)
	var sum float64
	for i := 0; i < taps; i++ {
		x := float64(i-half) + 0.5
		s := sinc(2*cut*x) * 2 * cut
		// Hann window.
		w := 0.5 - 0.5*math.Cos(2*math.Pi*(float64(i)+0.5)/float64(taps))
		win[i] = s * w
		sum += win[i]
	}
	if sum != 0 {
		for i := range win {
			win[i] /= sum
		}
	}

	for i := 0; i < n; i++ {
		pos := float64(i) / ratio
		base := int(math.Floor(pos))
		var acc float64
		for k := 0; k < taps; k++ {
			idx := base - half + k
			if idx < 0 || idx >= len(in) {
				continue
			}
			acc += float64(in[idx]) * win[k]
		}
		out[i] = float32(acc)
	}
	return out
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

// RMS is the level of a block, 0 to about 1.
func RMS(samples []float32) float32 {
	if len(samples) == 0 {
		return 0
	}
	var sum float64
	for _, s := range samples {
		sum += float64(s) * float64(s)
	}
	return float32(math.Sqrt(sum / float64(len(samples))))
}

// Trim cuts silence from both ends of a 16 kHz utterance, keeping 80 ms of
// lead-in. It uses 10 ms blocks so a single click does not hold a long
// silence in place.
func Trim(samples []float32, rate int) []float32 {
	out, _ := TrimOffset(samples, rate)
	return out
}

// TrimOffset is Trim, and also reports how much lead-in it cut.
func TrimOffset(samples []float32, rate int) ([]float32, time.Duration) {
	if len(samples) < rate/10 {
		return samples, 0
	}
	win := rate / 100
	n := len(samples) / win
	if n < 2 {
		return samples, 0
	}
	levels := make([]float32, n)
	var peak float32
	for i := 0; i < n; i++ {
		v := RMS(samples[i*win : (i+1)*win])
		levels[i] = v
		if v > peak {
			peak = v
		}
	}
	if peak < 0.004 {
		return samples, 0
	}
	threshold := peak * 0.06
	first, last := 0, n-1
	for first < n && levels[first] < threshold {
		first++
	}
	for last > first && levels[last] < threshold {
		last--
	}
	if first >= last {
		return samples, 0
	}
	pad := rate / 12 // 80 ms
	start := first*win - pad
	end := (last+1)*win + pad
	if start < 0 {
		start = 0
	}
	if end > len(samples) {
		end = len(samples)
	}
	if end-start < rate/5 {
		return samples, 0
	}
	return samples[start:end], time.Duration(start) * time.Second / time.Duration(rate)
}
