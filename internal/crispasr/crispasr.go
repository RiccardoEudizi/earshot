// Package crispasr binds the CrispASR speech engine through its C ABI.
//
// The shared library that ships with the app carries the Cohere Transcribe 2
// runtime (ggml/CPU). It is loaded on first use with purego, so this package
// needs no cgo and no headers.
package crispasr

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Result is one transcription. Word times are centiseconds from the start of
// the audio passed to Transcribe, as the CrispASR result ABI reports them.
type Result struct {
	Text  string
	Words []Word
}

// Word is one recognized word with its measured timing.
type Word struct {
	Text string
	T0   int64
	T1   int64
}

// openParams mirrors struct crispasr_open_params_v1 (ABI version 2).
type openParams struct {
	abiVersion int32
	nThreads   int32
	useGPU     int32
	verbosity  int32
	flashAttn  int32
	nGPULayers int32
	reserved   [6]int32
}

type apiFuncs struct {
	openWithParams    func(modelPath, backend string, params unsafe.Pointer) uintptr
	transcribeLang    func(session uintptr, pcm unsafe.Pointer, nSamples int32, lang string) uintptr
	resultFree        func(result uintptr)
	resultNSegments   func(result uintptr) int32
	resultSegmentText func(result uintptr, i int32) string
	resultNWords      func(result uintptr, i int32) int32
	resultWordText    func(result uintptr, i, j int32) string
	resultWordT0      func(result uintptr, i, j int32) int64
	resultWordT1      func(result uintptr, i, j int32) int64
	sessionClose      func(session uintptr)
}

var (
	apiOnce sync.Once
	api     apiFuncs
	apiErr  error
)

func loadAPI() error {
	apiOnce.Do(func() {
		apiErr = bind()
	})
	return apiErr
}

func bindFns(handle uintptr, fns *apiFuncs) error {
	bindings := []struct {
		name string
		ptr  any
	}{
		{"crispasr_session_open_with_params", &fns.openWithParams},
		{"crispasr_session_transcribe_lang", &fns.transcribeLang},
		{"crispasr_session_result_free", &fns.resultFree},
		{"crispasr_session_result_n_segments", &fns.resultNSegments},
		{"crispasr_session_result_segment_text", &fns.resultSegmentText},
		{"crispasr_session_result_n_words", &fns.resultNWords},
		{"crispasr_session_result_word_text", &fns.resultWordText},
		{"crispasr_session_result_word_t0", &fns.resultWordT0},
		{"crispasr_session_result_word_t1", &fns.resultWordT1},
		{"crispasr_session_close", &fns.sessionClose},
	}
	for _, b := range bindings {
		addr, err := symbol(handle, b.name)
		if err != nil {
			return fmt.Errorf("crispasr: symbol %s: %w", b.name, err)
		}
		purego.RegisterFunc(b.ptr, addr)
	}
	return nil
}

// Session is one loaded CrispASR model. Calls are serialized by the caller.
type Session struct {
	mu     sync.Mutex
	handle uintptr
}

// Open loads a Cohere Transcribe 2 nano GGUF with CrispASR's cohere_v2 backend
// on the CPU using threads threads.
func Open(modelPath string, threads int) (*Session, error) {
	if err := loadAPI(); err != nil {
		return nil, err
	}
	if threads < 1 {
		threads = 1
	}
	params := openParams{
		abiVersion: 2,
		nThreads:   int32(threads),
		useGPU:     0,
		verbosity:  0,
		flashAttn:  0,
		nGPULayers: 0,
	}
	h := api.openWithParams(modelPath, "cohere_v2", unsafe.Pointer(&params))
	runtime.KeepAlive(params)
	if h == 0 {
		return nil, errors.New("crispasr: cannot load model " + modelPath)
	}
	return &Session{handle: h}, nil
}

// Transcribe decodes 16 kHz mono float32 audio. lang is a Cohere language code
// or "" / "auto" to detect per utterance.
func (s *Session) Transcribe(samples []float32, lang string) (Result, error) {
	if s == nil {
		return Result{}, errors.New("crispasr: nil session")
	}
	if len(samples) == 0 {
		return Result{}, nil
	}
	if lang == "auto" {
		lang = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle == 0 {
		return Result{}, errors.New("crispasr: session is closed")
	}
	res := api.transcribeLang(s.handle, unsafe.Pointer(&samples[0]), int32(len(samples)), lang)
	runtime.KeepAlive(samples)
	if res == 0 {
		return Result{}, errors.New("crispasr: transcription failed")
	}
	defer api.resultFree(res)

	nSegs := int(api.resultNSegments(res))
	if nSegs <= 0 {
		return Result{}, nil
	}
	out := Result{}
	text := ""
	for i := 0; i < nSegs; i++ {
		segText := api.resultSegmentText(res, int32(i))
		if segText != "" {
			if text != "" {
				text += " "
			}
			text += segText
		}
		nWords := int(api.resultNWords(res, int32(i)))
		for j := 0; j < nWords; j++ {
			w := Word{
				Text: api.resultWordText(res, int32(i), int32(j)),
				T0:   api.resultWordT0(res, int32(i), int32(j)),
				T1:   api.resultWordT1(res, int32(i), int32(j)),
			}
			if w.Text != "" {
				out.Words = append(out.Words, w)
			}
		}
	}
	out.Text = text
	return out, nil
}

// Close releases the model.
func (s *Session) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handle != 0 {
		api.sessionClose(s.handle)
		s.handle = 0
	}
}
