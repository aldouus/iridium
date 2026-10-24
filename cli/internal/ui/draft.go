package ui

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"iridium/internal/config"
)

type draftFile struct {
	Body     string `json:"body"`
	ThreadID string `json:"thread_id"`
	ReplyAll bool   `json:"reply_all"`
	Forward  bool   `json:"forward"`
}

func (d draftFile) matches(threadID string, replyAll, forward bool) bool {
	return d.ThreadID == threadID && d.ReplyAll == replyAll && d.Forward == forward
}

func (d draftFile) blank() bool {
	return strings.TrimSpace(d.Body) == ""
}

type draftStore struct {
	path string
}

func newDraftStore() draftStore {
	return draftStore{path: filepath.Join(config.Dir(), "draft.json")}
}

func (s draftStore) read() (draftFile, error) {
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return draftFile{}, err
	}
	var d draftFile
	if err := json.Unmarshal(raw, &d); err != nil {
		return draftFile{}, err
	}
	return d, nil
}

func (s draftStore) write(d draftFile) error {
	if err := config.EnsureDir(); err != nil {
		return err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".draft-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func (s draftStore) remove() error {
	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s draftStore) matching(threadID string, replyAll, forward bool) (draftFile, bool) {
	d, err := s.read()
	if err != nil || d.blank() || !d.matches(threadID, replyAll, forward) {
		return draftFile{}, false
	}
	return d, true
}

func draftErrText(err error) string {
	var syn *json.SyntaxError
	var typ *json.UnmarshalTypeError
	if errors.As(err, &syn) || errors.As(err, &typ) {
		return "draft file is corrupt"
	}
	return "couldn't read draft"
}

func isDraftErr(s string) bool {
	return s == "draft file is corrupt" || s == "couldn't read draft" || strings.HasPrefix(s, "couldn't write draft")
}

func (m *Model) loadDraftState() {
	m.drafts = newDraftStore()
	d, err := m.drafts.read()
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.err = draftErrText(err)
		}
		return
	}
	if !d.blank() {
		m.recovered = d
		m.status = "draft recovered"
	}
}

func (m *Model) persistDraft() {
	if m.screen != screenCompose {
		return
	}
	existing, err := m.drafts.read()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		m.err = draftErrText(err)
		return
	}
	if err == nil && !existing.blank() && !existing.matches(m.thread.ID, m.replyAll, m.forward) {
		return
	}
	if strings.TrimSpace(m.compose.Value()) == "" {
		return
	}
	d := draftFile{
		Body:     m.compose.Value(),
		ThreadID: m.thread.ID,
		ReplyAll: m.replyAll,
		Forward:  m.forward,
	}
	if err := m.drafts.write(d); err != nil {
		m.err = "couldn't write draft: " + err.Error()
	}
}

func (m *Model) discardDraft() {
	d, err := m.drafts.read()
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.err = draftErrText(err)
		}
		return
	}
	if d.blank() || !d.matches(m.thread.ID, m.replyAll, m.forward) {
		return
	}
	if err := m.drafts.remove(); err != nil {
		m.err = "couldn't write draft: " + err.Error()
		return
	}
	m.recovered = draftFile{}
}

func (m Model) flushDraftOnExit() {
	if m.screen == screenCompose {
		m.persistDraft()
	}
}
