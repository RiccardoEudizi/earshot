//go:build linux

package capture

import (
	"fmt"
	"sync"

	"github.com/jfreymuth/pulse"
	"github.com/jfreymuth/pulse/proto"
)

// newWriter hands the samples of a Pulse stream to onData.
func newWriter(onData func([]float32)) pulse.Writer {
	return pulse.Float32Writer(func(samples []float32) (int, error) {
		onData(samples)
		return len(samples), nil
	})
}

// Open starts a 16 kHz mono capture.
func Open(kind Kind) (*Stream, error) {
	client, err := pulse.NewClient()
	if err != nil {
		return nil, fmt.Errorf("pulse: %w", err)
	}
	ch := make(chan []float32, 64)
	w := newWriter(func(s []float32) { push(ch, s) })

	opts := []pulse.RecordOption{
		pulse.RecordSampleRate(16000),
		pulse.RecordChannels(proto.ChannelMap{proto.ChannelMono}),
		pulse.RecordLatency(0.05),
	}
	name := "Microphone"
	if kind == System {
		sink, err := client.DefaultSink()
		if err != nil {
			client.Close()
			return nil, fmt.Errorf("pulse: no default output: %w", err)
		}
		opts = append(opts, pulse.RecordMonitor(sink))
		name = "System audio"
	} else {
		src, err := client.DefaultSource()
		if err != nil {
			client.Close()
			return nil, fmt.Errorf("pulse: no default microphone: %w", err)
		}
		opts = append(opts, pulse.RecordSource(src))
		name = src.Name()
	}

	rec, err := client.NewRecord(w, opts...)
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("pulse: %w", err)
	}
	rec.Start()

	var once sync.Once
	stop := func() {
		once.Do(func() {
			rec.Stop()
			rec.Close()
			client.Close()
			close(ch)
		})
	}
	return &Stream{Name: name, Frames: ch, closer: stop}, nil
}
