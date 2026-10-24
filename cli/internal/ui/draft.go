package ui

import (
	"encoding/json"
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

func draftPath() string {
	return filepath.Join(config.Dir(), "draft.json")
}

func readDraft() (draftFile, error) {
	raw, err := os.ReadFile(draftPath())
	if err != nil {
		return draftFile{}, err
	}
	var d draftFile
	if err := json.Unmarshal(raw, &d); err != nil {
		return draftFile{}, err
	}
	return d, nil
}

func (m Model) writeDraft(d draftFile) error {
	if err := config.EnsureDir(); err != nil {
		return err
	}
	raw, err := json.Marshal(d)
	if err != nil {
		return err
	}
	return os.WriteFile(draftPath(), raw, 0o600)
}

func (m *Model) saveDraft() {
	d := draftFile{
		Body:     m.compose.Value(),
		ThreadID: m.thread.ID,
		ReplyAll: m.replyAll,
		Forward:  m.forward,
	}
	if strings.TrimSpace(d.Body) == "" {
		_ = os.Remove(draftPath())
		return
	}
	_ = m.writeDraft(d)
}

func (m *Model) clearDraft() {
	m.recovered = draftFile{}
	_ = os.Remove(draftPath())
}

func (m *Model) maybeRestoreDraft() {
	d := m.recovered
	if strings.TrimSpace(d.Body) == "" {
		return
	}
	if d.ThreadID != m.thread.ID || d.Forward != m.forward || d.ReplyAll != m.replyAll {
		return
	}
	if strings.TrimSpace(m.compose.Value()) == "" {
		m.compose.SetValue(d.Body)
	}
	m.recovered = draftFile{}
}

func (m *Model) syncDraft(prev screen) {
	if m.screen == screenCompose {
		m.maybeRestoreDraft()
		m.saveDraft()
		return
	}
	if prev == screenCompose {
		m.clearDraft()
	}
}

func (m Model) flushDraftOnExit() {
	if m.screen == screenCompose && strings.TrimSpace(m.compose.Value()) != "" {
		m.saveDraft()
	}
}
