// Package prefs keeps the app's small preferences in one JSON file.
package prefs

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Prefs is what the app remembers between launches.
type Prefs struct {
	Source      int    `json:"source"`
	Diarize     bool   `json:"diarize"`
	MaxSpeakers string `json:"maxSpeakers"`
	ThemeMode   int    `json:"themeMode"`
	Language    string `json:"language"`
	Proofread   bool   `json:"proofread"`
}

// Defaults is the configuration of a fresh install.
func Defaults() Prefs {
	return Prefs{
		Diarize:     true,
		MaxSpeakers: "Auto",
		Language:    "auto",
	}
}

// Load reads path, falling back to Defaults.
func Load(path string) Prefs {
	p := Defaults()
	data, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	_ = json.Unmarshal(data, &p)
	if p.MaxSpeakers == "" {
		p.MaxSpeakers = "Auto"
	}
	if p.Language == "" {
		p.Language = "auto"
	}
	return p
}

// Save writes p atomically.
func Save(path string, p Prefs) error {
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
