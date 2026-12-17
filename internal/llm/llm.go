//go:build linux || windows

// Package llm runs a small GGUF model in-process through llama.cpp.
package llm

/*
#cgo CXXFLAGS: -I${SRCDIR}/include -std=c++17 -Wno-deprecated-declarations
#include <stdlib.h>
typedef struct proof_engine proof_engine;
proof_engine* proof_load(const char*, int, const char*, char*, int);
void proof_free(proof_engine*);
int proof_generate(proof_engine*, const char*, const char*, int, char*, int, char*, int);
*/
import "C"

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

// Supported is true where the in-process libraries are linked.
const Supported = true

// Engine is one loaded model. Generate is serialized.
type Engine struct {
	mu sync.Mutex
	p  *C.proof_engine
}

// New loads path with n threads.
func New(path string, threads int, backendDir string) (*Engine, error) {
	cpath := C.CString(path)
	cback := C.CString(backendDir)
	defer C.free(unsafe.Pointer(cpath))
	defer C.free(unsafe.Pointer(cback))
	errbuf := make([]byte, 512)
	p := C.proof_load(cpath, C.int(threads), cback, (*C.char)(unsafe.Pointer(&errbuf[0])), C.int(len(errbuf)))
	if p == nil {
		return nil, fmt.Errorf("llm: %s", cString(errbuf))
	}
	return &Engine{p: p}, nil
}

// Generate completes system+user, returning the assistant text.
func (e *Engine) Generate(system, user string, maxTokens int) (string, error) {
	if e == nil || e.p == nil {
		return "", errors.New("llm: engine is not loaded")
	}
	if maxTokens <= 0 {
		maxTokens = 64
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	csys := C.CString(system)
	cuser := C.CString(user)
	defer C.free(unsafe.Pointer(csys))
	defer C.free(unsafe.Pointer(cuser))
	out := make([]byte, maxTokens*8+512)
	errbuf := make([]byte, 512)
	rc := C.proof_generate(e.p, csys, cuser, C.int(maxTokens),
		(*C.char)(unsafe.Pointer(&out[0])), C.int(len(out)),
		(*C.char)(unsafe.Pointer(&errbuf[0])), C.int(len(errbuf)))
	if rc != 0 {
		return "", fmt.Errorf("llm: %s", cString(errbuf))
	}
	return cString(out), nil
}

// Close frees the model.
func (e *Engine) Close() {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.p != nil {
		C.proof_free(e.p)
		e.p = nil
	}
}

func cString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}
