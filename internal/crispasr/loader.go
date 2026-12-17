package crispasr

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
)

// findLibDir returns the first directory that holds the CrispASR shared
// library. EARSHOT_CRISPASR_DIR overrides the search.
func findLibDir() (string, error) {
	var candidates []string
	if d := os.Getenv("EARSHOT_CRISPASR_DIR"); d != "" {
		candidates = append(candidates, d)
	}
	platform := runtime.GOOS + "-" + runtime.GOARCH
	if d, err := mygo.App.Path(mygo.PathResources); err == nil && d != "" {
		candidates = append(candidates,
			filepath.Join(d, "crispasr"),
			filepath.Join(d, platform, "crispasr"),
			d,
		)
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(d, "crispasr"),
			filepath.Join(d, "resources", platform, "crispasr"),
			filepath.Join(d, "resources", "crispasr"),
			d,
		)
	}
	if _, file, _, ok := runtime.Caller(0); ok {
		root := filepath.Dir(filepath.Dir(filepath.Dir(file)))
		candidates = append(candidates,
			filepath.Join(root, "resources", platform, "crispasr"),
			filepath.Join(root, "resources", "crispasr"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		for d := wd; ; d = filepath.Dir(d) {
			candidates = append(candidates,
				filepath.Join(d, "resources", platform, "crispasr"),
				filepath.Join(d, "resources", "crispasr"),
			)
			if _, err := os.Stat(filepath.Join(d, "go.mod")); err == nil {
				break
			}
			if parent := filepath.Dir(d); parent == d {
				break
			}
		}
	}
	seen := map[string]bool{}
	for _, d := range candidates {
		abs, err := filepath.Abs(d)
		if err != nil || seen[abs] {
			continue
		}
		seen[abs] = true
		if hasLibrary(abs) {
			return abs, nil
		}
	}
	return "", fmt.Errorf("crispasr: shared library not found for %s (set EARSHOT_CRISPASR_DIR)", platform)
}

func hasLibrary(dir string) bool {
	for _, name := range libNames {
		if st, err := os.Stat(filepath.Join(dir, name)); err == nil && !st.IsDir() {
			return true
		}
	}
	return false
}

func bind() error {
	dir, err := findLibDir()
	if err != nil {
		return err
	}
	// Load the libraries CrispASR depends on first so its own library
	// resolves them against the copies shipped beside it.
	for _, name := range depNames {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if _, err := loadLibrary(p); err != nil {
			return fmt.Errorf("crispasr: load %s: %w", name, err)
		}
	}
	libPath := ""
	for _, name := range libNames {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			libPath = p
			break
		}
	}
	if libPath == "" {
		return fmt.Errorf("crispasr: no library in %s", dir)
	}
	h, err := loadLibrary(libPath)
	if err != nil {
		return fmt.Errorf("crispasr: load %s: %w", libPath, err)
	}
	return bindFns(h, &api)
}
