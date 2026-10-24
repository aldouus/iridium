package mail

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"iridium/internal/config"
)

type SnoozeFile struct {
	path string
	mu   sync.Mutex
}

type snoozeDoc struct {
	Threads map[string]string `json:"threads"`
}

func NewSnoozeFile(dir string) *SnoozeFile {
	if dir == "" {
		dir = config.Dir()
	}
	return &SnoozeFile{path: filepath.Join(dir, "snooze.json")}
}

func (s *SnoozeFile) Until(id string) (time.Time, bool) {
	doc := s.load()
	raw, ok := doc.Threads[id]
	if !ok {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (s *SnoozeFile) Set(id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return err
	}
	doc.Threads[id] = at.Format(time.RFC3339)
	return s.write(doc)
}

func (s *SnoozeFile) Clear(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return err
	}
	delete(doc.Threads, id)
	return s.write(doc)
}

func (s *SnoozeFile) Due(now time.Time) []string {
	doc := s.load()
	var ids []string
	for id, raw := range doc.Threads {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil || !t.After(now) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (s *SnoozeFile) load() snoozeDoc {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return snoozeDoc{Threads: map[string]string{}}
	}
	return doc
}

func (s *SnoozeFile) read() (snoozeDoc, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return snoozeDoc{Threads: map[string]string{}}, nil
		}
		return snoozeDoc{}, err
	}
	var doc snoozeDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return snoozeDoc{}, err
	}
	if doc.Threads == nil {
		doc.Threads = map[string]string{}
	}
	return doc, nil
}

func (s *SnoozeFile) write(doc snoozeDoc) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Chmod(s.path, 0o600)
}
