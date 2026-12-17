//go:build linux

package llm

/*
#cgo LDFLAGS: -L${SRCDIR}/lib/linux-amd64 -lllama -lggml -lggml-base -lstdc++ -Wl,-rpath,${SRCDIR}/lib/linux-amd64
*/
import "C"
