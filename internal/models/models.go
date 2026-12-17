// Package models downloads and verifies the on-device models.
package models

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// File is one file of the model set.
type File struct {
	Name   string
	URL    string
	Size   int64
	SHA256 string
}

// Files is the model set: Cohere Transcribe 2 Nano in Q8_0 GGUF for the
// CrispASR engine, Silero VAD, pyannote segmentation and a speaker embedding
// extractor.
var Files = []File{
	{
		Name:   "cohere-transcribe-2-nano/cohere-transcribe-2-nano-q8_0.gguf",
		URL:    "https://huggingface.co/cstr/cohere-transcribe-2.0-nano-GGUF/resolve/e6ea048e799a67d0d41085ccb48d72f34a6aaecb/cohere-transcribe-2-nano-q8_0.gguf",
		Size:   504498240,
		SHA256: "190d17c4cc5eb57cea55d4b8dae41ec1c033c6f7e8a7bd1efcd526d0cc4e9037",
	},
	{
		Name:   "silero_vad.onnx",
		URL:    "https://github.com/k2-fsa/sherpa-onnx/releases/download/asr-models/silero_vad.onnx",
		Size:   643854,
		SHA256: "9e2449e1087496d8d4caba907f23e0bd3f78d91fa552479bb9c23ac09cbb1fd6",
	},
	{
		Name:   "pyannote-segmentation-3.0.onnx",
		URL:    "https://huggingface.co/csukuangfj/sherpa-onnx-pyannote-segmentation-3-0/resolve/9403a6902bb58e3d5ae8c7e77c3422de279db2e0/model.onnx",
		Size:   5992913,
		SHA256: "220ad67ca923bef2fa91f2390c786097bf305bceb5e261d4af67b38e938e1079",
	},
	{
		Name:   "campplus.onnx",
		URL:    "https://github.com/k2-fsa/sherpa-onnx/releases/download/speaker-recongition-models/3dspeaker_speech_campplus_sv_zh-cn_16k-common.onnx",
		Size:   28281139,
		SHA256: "e6af4d4c444f3dab01d991bb9b7d5af98eb979e329f6c8880a19d5553561ed25",
	},
}

// Paths are the model files' locations.
type Paths struct {
	Root         string
	Model        string
	VAD          string
	Segmentation string
	Embedding    string
}

// Resolve maps the set's files into a model directory.
func Resolve(root string) Paths {
	return Paths{
		Root:         root,
		Model:        filepath.Join(root, "cohere-transcribe-2-nano", "cohere-transcribe-2-nano-q8_0.gguf"),
		VAD:          filepath.Join(root, "silero_vad.onnx"),
		Segmentation: filepath.Join(root, "pyannote-segmentation-3.0.onnx"),
		Embedding:    filepath.Join(root, "campplus.onnx"),
	}
}

// SpeechSize is the speech model's download size.
func SpeechSize() int64 { return Files[0].Size }

// TotalSize is the download's size.
func TotalSize() int64 {
	var n int64
	for _, f := range Files {
		n += f.Size
	}
	return n
}

// Downloader fetches the set into a directory.
type Downloader struct {
	Root   string
	Client *http.Client
	// Files overrides the embedded set, for tests and other model packs.
	Files []File
}

func (d *Downloader) set() []File {
	if d.Files != nil {
		return d.Files
	}
	return Files
}

// New returns a downloader rooted at dir.
func New(dir string) *Downloader {
	return &Downloader{
		Root:   dir,
		Client: &http.Client{},
	}
}

// Missing lists files not yet present with the right size.
func (d *Downloader) Missing() []File {
	var out []File
	for _, f := range d.set() {
		st, err := os.Stat(filepath.Join(d.Root, f.Name))
		if err != nil || st.Size() != f.Size {
			out = append(out, f)
		}
	}
	return out
}

// Ready reports whether every file is present.
func (d *Downloader) Ready() bool { return len(d.Missing()) == 0 }

// Progress is called as the download advances. File is the base name being
// fetched, Done is how many bytes of the whole set are on disk.
type Progress func(file string, done, total int64)

var ErrCanceled = errors.New("model download canceled")

// Ensure downloads what is missing, resuming partial files.
func (d *Downloader) Ensure(ctx context.Context, progress Progress) error {
	if err := os.MkdirAll(d.Root, 0o755); err != nil {
		return err
	}
	missing := d.Missing()
	files := d.set()
	var total int64
	for _, f := range files {
		total += f.Size
	}
	var done int64
	// Count what is already there so the bar starts where the user left it.
	for _, f := range files {
		path := filepath.Join(d.Root, f.Name)
		if st, err := os.Stat(path); err == nil {
			done += min(st.Size(), f.Size)
			continue
		}
		if st, err := os.Stat(path + ".part"); err == nil {
			done += min(st.Size(), f.Size)
		}
	}
	report := func(file string) {
		if progress != nil {
			progress(file, done, total)
		}
	}
	report("")

	for _, f := range missing {
		if err := d.fetch(ctx, f, func(n int64) {
			done += n
			report(filepath.Base(f.Name))
		}); err != nil {
			return err
		}
	}
	if progress != nil {
		progress("", done, total)
	}
	return nil
}

func (d *Downloader) fetch(ctx context.Context, f File, advance func(int64)) error {
	dst := filepath.Join(d.Root, f.Name)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	part := dst + ".part"
	var offset int64
	if st, err := os.Stat(part); err == nil {
		offset = st.Size()
	}
	if offset > f.Size {
		os.Remove(part)
		offset = 0
	}
	if offset == f.Size {
		return finish(part, dst, f)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := d.Client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		offset = 0
	case http.StatusPartialContent:
	default:
		return fmt.Errorf("%s: %s", f.Name, resp.Status)
	}

	out, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if offset > 0 {
		if _, err := out.Seek(offset, io.SeekStart); err != nil {
			out.Close()
			return err
		}
	} else if err := out.Truncate(0); err != nil {
		out.Close()
		return err
	}

	buf := make([]byte, 256*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				out.Close()
				return err
			}
			advance(int64(n))
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			out.Close()
			return readErr
		}
		if ctx.Err() != nil {
			out.Close()
			return ErrCanceled
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	st, err := os.Stat(part)
	if err != nil {
		return err
	}
	if st.Size() != f.Size {
		return fmt.Errorf("%s: got %d bytes, want %d", f.Name, st.Size(), f.Size)
	}
	return finish(part, dst, f)
}

func finish(part, dst string, f File) error {
	if err := verify(part, f); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dst)
}

func verify(path string, f File) error {
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.Copy(h, fh); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(got, f.SHA256) {
		return fmt.Errorf("%s: checksum mismatch", f.Name)
	}
	return nil
}

// HumanSize renders bytes as MB with no decimals.
func HumanSize(n int64) string {
	return fmt.Sprintf("%.0f MB", float64(n)/(1024*1024))
}
