//go:build linux || windows || darwin

package capture

import (
	"context"
	"errors"
	"sync"
	"time"

	"earshot/internal/audio"
)

// OpenFile plays a WAV file into the capture pipeline in real time. It is
// how the pipeline is exercised without a sound card, and how a recording
// can be re-transcribed.
func OpenFile(path string) (*Stream, error) {
	samples, rate, err := audio.ReadWAV(path)
	if err != nil {
		return nil, err
	}
	if rate != 16000 {
		samples = audio.Resample(samples, rate, 16000)
	}
	if len(samples) == 0 {
		return nil, errors.New("capture: empty file")
	}
	ch := make(chan []float32, 64)
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(ch)
		const block = 3200 // 200 ms
		tk := time.NewTicker(200 * time.Millisecond)
		defer tk.Stop()
		pos := 0
		for {
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
				end := pos + block
				if end > len(samples) {
					end = len(samples)
				}
				part := make([]float32, end-pos)
				copy(part, samples[pos:end])
				push(ch, part)
				pos = end
				if pos >= len(samples) {
					pos = 0
				}
			}
		}
	}()
	var once sync.Once
	return &Stream{
		Name:   "File: " + path,
		Frames: ch,
		closer: func() {
			once.Do(func() {
				cancel()
				wg.Wait()
			})
		},
	}, nil
}
