package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/lto-driving-school-tdc-pdc-course/internal/school"
)

// Store keeps the register in memory and on disk in one plain JSON file.
// Writes go to a temporary file in the same directory and are then renamed over
// the old one, so a crash or a full disk leaves the previous good file intact.
type Store struct {
	mu    sync.RWMutex
	path  string
	log   *school.Log
	chain school.ChainReport
	now   func() time.Time
}

// OpenStore loads the data file, or starts an empty register if there is none
// yet. An empty, cut-off or unreadable file is refused, never opened as empty.
// A file whose hash chain does not verify is opened so it can be inspected, and
// the break is reported on every page; no record can be issued from it.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, log: &school.Log{}, now: time.Now}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		s.chain = s.log.Verify()
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new register", absolute)
	}
	loaded := &school.Log{}
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (it may be cut off): put your backup copy in its place: %w", absolute, err)
	}
	if loaded.Entries == nil {
		return nil, fmt.Errorf("the data file %s holds no register: it is not this tool's file, or it is damaged", absolute)
	}
	s.log = loaded
	s.chain = loaded.Verify()
	return s, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn against the log and its chain report under a read lock.
func (s *Store) Read(fn func(l *school.Log, chain school.ChainReport)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.log, s.chain)
}

// Append adds one entry. The entry is added to a copy, the copy is saved, and
// only then does it replace what is in memory.
func (s *Store) Append(in school.Entry) (school.Entry, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := &school.Log{Entries: append([]school.Entry(nil), s.log.Entries...)}
	e, warnings, err := school.Append(next, in, s.now())
	if err != nil {
		return school.Entry{}, nil, err
	}
	if err := s.save(next); err != nil {
		return school.Entry{}, nil, err
	}
	s.log = next
	if s.chain.OK {
		s.chain = school.ChainReport{OK: true, Entries: len(next.Entries)}
	}
	return e, warnings, nil
}

func (s *Store) save(l *school.Log) error {
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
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
	// Student names and LTMS client IDs: readable by the account that runs the tool and nobody else.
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
