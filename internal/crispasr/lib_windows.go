//go:build windows

package crispasr

import (
	"fmt"
	"syscall"
)

var libNames = []string{"crispasr.dll"}

// The DLLs carry a distinct prefix so they never resolve to the llama.cpp
// ggml copies the app loads for proofreading.
var depNames = []string{"cgml-base.dll", "cgml-cpu.dll", "cgml.dll"}

func loadLibrary(path string) (uintptr, error) {
	h, err := syscall.LoadLibrary(path)
	return uintptr(h), err
}

func symbol(handle uintptr, name string) (uintptr, error) {
	addr, err := syscall.GetProcAddress(syscall.Handle(handle), name)
	if err != nil {
		return 0, err
	}
	if addr == 0 {
		return 0, fmt.Errorf("not found")
	}
	return uintptr(addr), nil
}
