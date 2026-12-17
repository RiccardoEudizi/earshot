//go:build !linux && !windows

package llm

import "errors"

// Supported is false where the in-process llama.cpp build is not wired yet.
const Supported = false

// ErrUnsupported is returned on platforms without a llama.cpp library.
var ErrUnsupported = errors.New("llama.cpp is not available on this platform")

// Engine is a stub on unsupported platforms.
type Engine struct{}

// New always fails here.
func New(path string, threads int, backendDir string) (*Engine, error) {
	return nil, ErrUnsupported
}

// Generate always fails here.
func (e *Engine) Generate(system, user string, maxTokens int) (string, error) {
	return "", ErrUnsupported
}

// Close does nothing.
func (e *Engine) Close() {}
