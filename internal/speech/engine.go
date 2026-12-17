// Package speech wraps the on-device speech models: Cohere Transcribe 2 Nano
// through CrispASR for the transcript, Silero for speech detection, pyannote
// and CAM++ for speakers.
package speech

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"

	sherpa "github.com/k2-fsa/sherpa-onnx-go/v2/sherpa_onnx"

	"earshot/internal/crispasr"
	"earshot/internal/models"
)

// Word is one recognized word with timings in seconds from the start of the
// utterance.
type Word struct {
	Text  string
	Start float32
	End   float32
}

// Transcript is one utterance's text.
type Transcript struct {
	Text  string
	Words []Word
}

// DiarThreshold is the cosine-distance cutoff for automatic speaker
// clustering. Lower values split one voice into several speakers; 0.7 keeps
// four-person conversations together on CAM++ embeddings.
const DiarThreshold float32 = 0.7

// DiarThresholdFor returns the default unless EARSHOT_DIAR_THRESHOLD
// overrides it. Higher values merge more voices; lower values split them.
func DiarThresholdFor() float32 {
	if v := os.Getenv("EARSHOT_DIAR_THRESHOLD"); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil && f > 0.05 && f < 1 {
			return float32(f)
		}
	}
	return DiarThreshold
}

// Turn is a stretch of one speaker in a recording.
type Turn struct {
	Start      float32
	End        float32
	Speaker    int
	Confidence float32
}

// Engine owns the models. It is safe to use from several goroutines; the
// recognizer serializes inference.
type Engine struct {
	paths   models.Paths
	threads int

	mu   sync.Mutex
	rec  *crispasr.Session
	emb  *sherpa.SpeakerEmbeddingExtractor
	diar *sherpa.OfflineSpeakerDiarization
}

// New loads the models. It takes several seconds the first time.
func New(paths models.Paths, threads int) (*Engine, error) {
	return NewWith(paths, threads, "cpu")
}

// NewWith loads the models on an execution provider, such as "cpu" or
// "directml".
func NewWith(paths models.Paths, threads int, provider string) (*Engine, error) {
	if threads < 1 {
		threads = 1
	}
	if provider == "" {
		provider = "cpu"
	}
	rec, err := crispasr.Open(paths.Model, threads)
	if err != nil {
		return nil, fmt.Errorf("speech: cannot load Cohere Transcribe 2 Nano: %w", err)
	}

	e := &Engine{paths: paths, threads: threads, rec: rec}

	// Diarization happens after the recording, so it can use all the cores
	// even though the live recognizer stays at a lower thread count.
	diarThreads := runtime.NumCPU()
	if diarThreads > 8 {
		diarThreads = 8
	}
	if diarThreads < 2 {
		diarThreads = 2
	}
	emb := sherpa.NewSpeakerEmbeddingExtractor(&sherpa.SpeakerEmbeddingExtractorConfig{
		Model:      paths.Embedding,
		NumThreads: 2,
		Provider:   provider,
	})
	if emb == nil {
		rec.Close()
		return nil, fmt.Errorf("speech: cannot load speaker embeddings")
	}
	e.emb = emb

	shift := float32(0.4)
	if v := os.Getenv("EARSHOT_DIAR_SHIFT"); v != "" {
		if f, err := strconv.ParseFloat(v, 32); err == nil && f > 0 && f < 0.8 {
			shift = float32(f)
		}
	}
	dia := sherpa.NewOfflineSpeakerDiarization(&sherpa.OfflineSpeakerDiarizationConfig{
		Segmentation: sherpa.OfflineSpeakerSegmentationModelConfig{
			Pyannote: sherpa.OfflineSpeakerSegmentationPyannoteModelConfig{
				Model:            paths.Segmentation,
				WindowShiftRatio: shift,
			},
			NumThreads: diarThreads,
			Provider:   provider,
		},
		Embedding: sherpa.SpeakerEmbeddingExtractorConfig{
			Model:      paths.Embedding,
			NumThreads: 2,
			Provider:   provider,
		},
		Clustering: sherpa.FastClusteringConfig{
			Threshold:         DiarThresholdFor(),
			ComputeConfidence: 1,
		},
	})
	if dia == nil {
		sherpa.DeleteSpeakerEmbeddingExtractor(emb)
		rec.Close()
		return nil, fmt.Errorf("speech: cannot load diarization")
	}
	e.diar = dia
	return e, nil
}

// Warmup runs the encoder once, so the first live utterance is not the
// call that pays for the cold graph.
func (e *Engine) Warmup() {
	silence := make([]float32, 16000)
	e.Transcribe(silence)
}

// Close releases the models.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.diar != nil {
		sherpa.DeleteOfflineSpeakerDiarization(e.diar)
		e.diar = nil
	}
	if e.emb != nil {
		sherpa.DeleteSpeakerEmbeddingExtractor(e.emb)
		e.emb = nil
	}
	if e.rec != nil {
		e.rec.Close()
		e.rec = nil
	}
}

// Transcribe decodes 16 kHz mono audio.
func (e *Engine) Transcribe(samples []float32) Transcript {
	return e.TranscribeLang(samples, "")
}

// TranscribeLang decodes 16 kHz mono audio with an explicit Cohere language
// code, or "" / "auto" to let the model detect it per utterance.
func (e *Engine) TranscribeLang(samples []float32, lang string) Transcript {
	if len(samples) == 0 {
		return Transcript{}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.rec == nil {
		return Transcript{}
	}
	res, err := e.rec.Transcribe(samples, lang)
	if err != nil {
		return Transcript{}
	}
	t := Transcript{Text: strings.TrimSpace(res.Text)}
	if n := len(res.Words); n > 0 {
		t.Words = make([]Word, 0, n)
		for _, w := range res.Words {
			text := strings.TrimSpace(w.Text)
			if text == "" {
				continue
			}
			t.Words = append(t.Words, Word{
				Text:  text,
				Start: float32(w.T0) / 100,
				End:   float32(w.T1) / 100,
			})
		}
	}
	return t
}

// Embedding returns a normalized voice embedding for 16 kHz audio.
func (e *Engine) Embedding(samples []float32) []float32 {
	if len(samples) == 0 {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.emb == nil {
		return nil
	}
	stream := e.emb.CreateStream()
	defer sherpa.DeleteOnlineStream(stream)
	stream.AcceptWaveform(16000, samples)
	stream.InputFinished()
	if !e.emb.IsReady(stream) {
		return nil
	}
	v := e.emb.Compute(stream)
	normalize(v)
	return v
}

// Diarize finds speaker turns in a whole recording. numSpeakers of 0 lets
// the clustering decide; threshold is the cosine distance (0.3–0.7).
func (e *Engine) Diarize(samples []float32, numSpeakers int, threshold float32) []Turn {
	if len(samples) < 16000 || (numSpeakers <= 1 && threshold <= 0) {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.diar == nil {
		return nil
	}
	if threshold <= 0 {
		threshold = 0.5
	}
	e.diar.SetConfig(&sherpa.OfflineSpeakerDiarizationConfig{
		Clustering: sherpa.FastClusteringConfig{
			NumClusters: numSpeakers,
			Threshold:   threshold,
		},
	})
	segs := e.diar.Process(samples)
	out := make([]Turn, 0, len(segs))
	for _, s := range segs {
		out = append(out, Turn{Start: s.Start, End: s.End, Speaker: s.Speaker, Confidence: s.Confidence})
	}
	return out
}

// Cosine returns the similarity of two embeddings.
func Cosine(a, b []float32) float32 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float32
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / float32(math.Sqrt(float64(na*nb)))
}

func normalize(v []float32) {
	var n float32
	for _, x := range v {
		n += x * x
	}
	if n == 0 {
		return
	}
	n = float32(math.Sqrt(float64(n)))
	for i := range v {
		v[i] /= n
	}
}
