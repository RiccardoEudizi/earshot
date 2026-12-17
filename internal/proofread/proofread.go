// Package proofread runs LFM2.5 in-process through llama.cpp to review
// finished transcript lines for grammar and obvious recognition errors.
package proofread

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"

	"earshot/internal/llm"
	"earshot/internal/session"
	"earshot/internal/spell"
)

// Errors callers may show directly.
var (
	ErrNoModel   = errors.New("the LFM2.5 model has not been downloaded")
	ErrNoRuntime = errors.New("llama.cpp is not available on this platform")
)

// Manager owns the optional model and its in-process llama.cpp engine.
type Manager struct {
	ModelDir   string
	BackendDir string
	Threads    int

	mu     sync.Mutex
	engine *llm.Engine
}

// New returns a manager rooted at the app's model directory. backendDir
// holds the ggml CPU backend libraries at run time.
func New(modelDir, backendDir string) *Manager {
	threads := runtime.NumCPU()
	if threads > 8 {
		threads = 8
	}
	if threads < 2 {
		threads = 2
	}
	return &Manager{ModelDir: modelDir, BackendDir: backendDir, Threads: threads}
}

// Available reports whether the cgo build includes llama.cpp.
func (m *Manager) Available() bool { return llm.Supported }

// Ready reports whether the model and runtime are both available.
func (m *Manager) Ready() bool { return m.Available() && m.ModelPresent() }

// Start loads the GGUF if it is not loaded yet.
func (m *Manager) Start(ctx context.Context) error {
	if !m.Available() {
		return ErrNoRuntime
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.engine != nil {
		return nil
	}
	if !m.ModelPresent() {
		return ErrNoModel
	}
	backend := os.Getenv("EARSHOT_LLAMA_BACKENDS")
	if backend == "" {
		backend = m.BackendDir
	}
	e, err := llm.New(m.ModelPath(), m.Threads, backend)
	if err != nil {
		return err
	}
	m.engine = e
	return nil
}

// Stop unloads the model and frees its memory.
func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.engine != nil {
		m.engine.Close()
		m.engine = nil
	}
}

// Correct proofreads one line. lang is a Cohere language code or "auto".
func (m *Manager) Correct(ctx context.Context, text, lang string) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{Original: text, Corrected: text}, nil
	}
	if err := m.Start(ctx); err != nil {
		return Result{}, err
	}
	m.mu.Lock()
	eng := m.engine
	m.mu.Unlock()
	if eng == nil {
		return Result{}, ErrNoRuntime
	}
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	out, err := eng.Generate(systemPrompt(lang), text, maxTokens(text))
	if err != nil {
		return Result{}, err
	}
	corrected := cleanOutput(out)
	res := Review(text, corrected)
	base := res.Corrected
	if res.Verdict == Rejected {
		base = text
	}
	// The model sometimes leaves an unusual word alone. A compact
	// dictionary catches clear one-edit misspellings such as capoteno.
	if fixed, n := spell.Fix(base, lang); n > 0 {
		d := ComputeDiff(text, fixed)
		res = Result{Original: text, Corrected: fixed, Verdict: Accepted, Edits: d.Edits}
	}
	return res, nil
}

// Sanitize reverts stored corrections that the current guardrail would
// reject. It upgrades sessions written by older builds without loading the
// model.
func Sanitize(s *session.Session) int {
	if s == nil {
		return 0
	}
	reverted := 0
	for i := range s.Segments {
		seg := &s.Segments[i]
		if !seg.Corrected || seg.Original == "" {
			continue
		}
		res := Review(seg.Original, seg.Text)
		if res.Verdict == Accepted && res.Changed() {
			continue
		}
		seg.Text = seg.Original
		seg.Corrected = false
		reverted++
	}
	return reverted
}
