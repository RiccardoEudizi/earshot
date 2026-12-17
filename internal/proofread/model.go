package proofread

import (
	"context"
	"os"
	"path/filepath"

	"earshot/internal/models"
)

// Model is the optional LFM2.5 proofreading checkpoint. Q4_K_M is the
// smallest quantization that followed the correction prompt reliably in
// testing; the QAD Q4_0 file currently fails to load in llama.cpp.
var Model = models.File{
	Name:   "LFM2.5-350M-Q4_K_M.gguf",
	URL:    "https://huggingface.co/LiquidAI/LFM2.5-350M-GGUF/resolve/657e078c94084481950a2d555a941481f715536b/LFM2.5-350M-Q4_K_M.gguf",
	Size:   229312224,
	SHA256: "7e6f72643caafc9a68256686638c4d7916f2cec76d1df478d4c3ddcd95a6aed4",
}

// ModelPath returns the file to load, honoring EARSHOT_PROOFREAD_MODEL.
func (m *Manager) ModelPath() string {
	if p := os.Getenv("EARSHOT_PROOFREAD_MODEL"); p != "" {
		return p
	}
	return filepath.Join(m.ModelDir, Model.Name)
}

// ModelPresent reports whether the model file is there with the right size.
func (m *Manager) ModelPresent() bool {
	st, err := os.Stat(m.ModelPath())
	return err == nil && st.Size() == Model.Size
}

// ModelSize is the download size.
func ModelSize() int64 { return Model.Size }

// EnsureModel downloads the GGUF into the manager's model directory.
func (m *Manager) EnsureModel(ctx context.Context, progress models.Progress) error {
	if os.Getenv("EARSHOT_PROOFREAD_MODEL") != "" {
		return nil
	}
	dl := models.New(m.ModelDir)
	dl.Files = []models.File{Model}
	return dl.Ensure(ctx, progress)
}
