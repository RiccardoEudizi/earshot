//go:build !windows

package crispasr

import (
	"runtime"

	"github.com/ebitengine/purego"
)

var libNames = func() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"libcrispasr.dylib"}
	default:
		return []string{"libcrispasr.so", "libcrispasr.so.1", "libcrispasr.so.0.8.60"}
	}
}()

var depNames = func() []string {
	if runtime.GOOS == "darwin" {
		return nil
	}
	return []string{
		"libgomp.so.1",
		"libgfortran.so.5",
		"libquadmath.so.0",
		"libopenblas.so.0",
		"libggml-base.so.1",
		"libggml-cpu.so.1",
		"libggml.so.1",
	}
}()

func loadLibrary(path string) (uintptr, error) {
	return purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
}

func symbol(handle uintptr, name string) (uintptr, error) {
	return purego.Dlsym(handle, name)
}
