package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/pina-abaca-fiber-traceability/internal/trace"
)

// Store keeps the custody log in memory and on disk in one plain JSON file.
//
// There is no database and no server. Writes go to a temporary file in the same
// directory and are renamed over the old one, so a crash, a full disk or a
// closed laptop leaves the previous good file intact rather than half of a new
// one. Memory is only changed after the file is safely written.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *trace.Register
}

// OpenStore loads the data file, or starts an empty log if there is not one
// yet. It does not create the file until something is saved. An empty or
// unreadable file is refused rather than silently opened as a new log, because
// opening it as new would hide the loss of a provenance record.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: trace.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new log", absolute)
	}
	loaded := trace.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the owner always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock.
func (s *Store) Read(fn func(r *trace.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Write runs fn against a copy of the register under a write lock, saves the
// copy, and only then makes it the register. If fn or the save fails, memory
// and disk both still hold what they held before.
func (s *Store) Write(fn func(r *trace.Register) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := json.Marshal(s.register)
	if err != nil {
		return fmt.Errorf("could not copy the log: %w", err)
	}
	next := trace.New()
	if err := json.Unmarshal(raw, next); err != nil {
		return fmt.Errorf("could not copy the log: %w", err)
	}
	next.Normalise()
	if err := fn(next); err != nil {
		return err
	}
	if err := s.save(next); err != nil {
		return err
	}
	s.register = next
	return nil
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target, with owner-only permissions.
func (s *Store) save(register *trace.Register) error {
	raw, err := json.MarshalIndent(register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the log: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The log holds the names and places of a community's growers and weavers.
	// It is readable by its owner and nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
