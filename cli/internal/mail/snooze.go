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

type SnoozeDue struct {
	ID string
	At time.Time
}

func NewSnoozeFile(dir string) *SnoozeFile {
	if dir == "" {
		dir = config.Dir()
	}
	return &SnoozeFile{path: filepath.Join(dir, "snooze.json")}
}

func (s *SnoozeFile) Until(id string) (time.Time, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return time.Time{}, false, err
	}
	raw, ok := doc.Threads[id]
	if !ok {
		return time.Time{}, false, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, false, err
	}
	return t, true, nil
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

func (s *SnoozeFile) ClearIf(id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return err
	}
	raw, ok := doc.Threads[id]
	if !ok {
		return nil
	}
	got, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return err
	}
	if !got.Equal(at) {
		return nil
	}
	delete(doc.Threads, id)
	return s.write(doc)
}

func (s *SnoozeFile) Due(now time.Time) ([]SnoozeDue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return nil, err
	}
	var ids []SnoozeDue
	for id, raw := range doc.Threads {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, err
		}
		if !t.After(now) {
			ids = append(ids, SnoozeDue{ID: id, At: t})
		}
	}
	return ids, nil
}

func (s *SnoozeFile) Pending(now time.Time) ([]SnoozeDue, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, err := s.read()
	if err != nil {
		return nil, err
	}
	var ids []SnoozeDue
	for id, raw := range doc.Threads {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, err
		}
		if t.After(now) {
			ids = append(ids, SnoozeDue{ID: id, At: t})
		}
	}
	return ids, nil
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
