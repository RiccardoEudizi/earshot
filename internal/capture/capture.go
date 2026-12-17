// Package capture reads system audio and microphone audio as 16 kHz mono
// float32 frames.
package capture

// Kind is what to record.
type Kind int

const (
	// System is the audio the machine plays: the output mix.
	System Kind = iota
	// Mic is the default microphone.
	Mic
)

// Stream is a running capture. Frames arrive as 16 kHz mono blocks, about
// 20 ms each. The channel closes when the stream stops.
type Stream struct {
	Name   string
	Frames <-chan []float32

	closer func()
}

// Stop ends the stream and waits for the capture to release its device.
func (s *Stream) Stop() {
	if s == nil {
		return
	}
	if s.closer != nil {
		s.closer()
		s.closer = nil
	}
}

// push sends a block without blocking the audio callback. When the reader
// falls behind, the oldest blocks go first: a live transcript wants the
// present more than a backlog.
func push(ch chan []float32, samples []float32) {
	select {
	case ch <- samples:
	default:
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- samples:
		default:
		}
	}
}
