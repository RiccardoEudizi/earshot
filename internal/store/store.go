// Package store keeps sessions on disk: one directory per recording, with
// its audio and a session.json.
package store

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"earshot/internal/session"
)

// Store is a directory of sessions.
type Store struct{ Root string }

// New returns a store rooted at dir, creating it.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{Root: dir}, nil
}

// Dir is where a session's files live.
func (s *Store) Dir(id string) string { return filepath.Join(s.Root, id) }

// Create makes a session's directory and returns it.
func (s *Store) Create(id string) (string, error) {
	dir := s.Dir(id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return dir, nil
}

// Save writes the session's metadata.
func (s *Store) Save(sess *session.Session) error {
	dir := s.Dir(sess.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "session.json.tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "session.json"))
}

// Load reads one session.
func (s *Store) Load(id string) (*session.Session, error) {
	return s.loadFile(filepath.Join(s.Dir(id), "session.json"))
}

func (s *Store) loadFile(path string) (*session.Session, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var sess session.Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &sess, nil
}

// List reads every session, newest first.
func (s *Store) List() ([]*session.Session, error) {
	entries, err := os.ReadDir(s.Root)
	if err != nil {
		return nil, err
	}
	var out []*session.Session
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		sess, err := s.Load(e.Name())
		if err != nil {
			continue
		}
		out = append(out, sess)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.After(out[j].Started) })
	return out, nil
}

// Delete removes a session and its audio.
func (s *Store) Delete(id string) error {
	dir := s.Dir(id)
	if filepath.Dir(dir) != filepath.Clean(s.Root) {
		return fmt.Errorf("store: %s is not in %s", id, s.Root)
	}
	return os.RemoveAll(dir)
}
