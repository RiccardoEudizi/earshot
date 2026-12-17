//go:build windows

package llm

/*
#cgo LDFLAGS: -L${SRCDIR}/../../resources/windows-amd64 -l:llama.dll -l:ggml.dll -l:ggml-base.dll -static-libgcc -static-libstdc++
*/
import "C"
