package speech

import (
	"fmt"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"
)

// Segment is one stretch of speech found by the VAD. Start is the sample
// offset in the stream the segmenter was fed.
type Segment struct {
	Start   int64
	Samples []float32
}

// Segmenter turns a 16 kHz stream into utterances.
type Segmenter struct {
	vad     *sherpa.VoiceActivityDetector
	pending []float32
	total   int64
}

// NewSegmenter loads Silero VAD.
func NewSegmenter(model string) (*Segmenter, error) {
	cfg := sherpa.VadModelConfig{
		SileroVad: sherpa.SileroVadModelConfig{
			Model:              model,
			Threshold:          0.5,
			MinSilenceDuration: 0.35,
			MinSpeechDuration:  0.20,
			WindowSize:         512,
			MaxSpeechDuration:  6,
		},
		SampleRate: 16000,
		NumThreads: 1,
		Provider:   "cpu",
	}
	vad := sherpa.NewVoiceActivityDetector(&cfg, 120)
	if vad == nil {
		return nil, fmt.Errorf("speech: cannot load VAD")
	}
	return &Segmenter{vad: vad}, nil
}

// Close releases the VAD.
func (s *Segmenter) Close() {
	if s.vad != nil {
		sherpa.DeleteVoiceActivityDetector(s.vad)
		s.vad = nil
	}
}

// Push accepts any number of samples and returns the utterances that
// completed.
func (s *Segmenter) Push(samples []float32) []Segment {
	if s.vad == nil || len(samples) == 0 {
		return nil
	}
	s.pending = append(s.pending, samples...)
	for len(s.pending) >= 512 {
		s.vad.AcceptWaveform(s.pending[:512])
		s.pending = s.pending[512:]
		s.total += 512
	}
	return s.collect()
}

// Flush ends the stream, returning the last utterance.
func (s *Segmenter) Flush() []Segment {
	if s.vad == nil {
		return nil
	}
	if len(s.pending) > 0 {
		s.vad.AcceptWaveform(s.pending)
		s.total += int64(len(s.pending))
		s.pending = nil
	}
	s.vad.Flush()
	return s.collect()
}

func (s *Segmenter) collect() []Segment {
	var out []Segment
	for !s.vad.IsEmpty() {
		front := s.vad.Front()
		if front != nil && len(front.Samples) > 0 {
			out = append(out, Segment{Start: front.Start, Samples: front.Samples})
		}
		s.vad.Pop()
	}
	return out
}
