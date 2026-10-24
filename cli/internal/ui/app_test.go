package ui

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/config"
	"iridium/internal/mail"
	"iridium/internal/theme"
)

func settle(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	seen := 0
	var walk func(Model, tea.Cmd) Model
	walk = func(m Model, cmd tea.Cmd) Model {
		if cmd == nil {
			return m
		}
		seen++
		if seen > 30 {
			t.Fatal("cmd loop")
		}
		msg := cmd()
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				m = walk(m, c)
			}
			return m
		}
		if _, ok := msg.(tickMsg); ok {
			next, _ := m.Update(msg)
			return next.(Model)
		}
		next, cmd := m.Update(msg)
		return walk(next.(Model), cmd)
	}
	return walk(m, cmd)
}

func testModel(t *testing.T) Model {
	t.Helper()
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	m := New(config.Config{Demo: true}, theme.Monochrome(), mail.Demo(), false)
	m.width, m.height = 80, 24
	return m
}

func TestSignInCentered(t *testing.T) {
	m := testModel(t)
	v := m.View()
	if !strings.Contains(v, "Sign in to read your mail.") {
		t.Fatalf("missing sentence:\n%s", v)
	}
	if !strings.Contains(v, "Sign in with Google") {
		t.Fatalf("missing button:\n%s", v)
	}
	lines := strings.Split(v, "\n")
	idx := -1
	for i, ln := range lines {
		if strings.Contains(ln, "Sign in to read your mail.") {
			idx = i
			if !strings.HasPrefix(strings.TrimRight(ln, " "), " ") && !strings.HasPrefix(ln, " ") {
				t.Fatalf("sign-in is not horizontally centered: %q", ln)
			}
			break
		}
	}
	if idx < 4 {
		t.Fatalf("sign-in not vertically centered, sentence on line %d\n%s", idx, v)
	}
}

func TestAuthThenListTabs(t *testing.T) {
	m := testModel(t)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = settle(t, next.(Model), cmd)
	v := m.View()
	if !strings.Contains(v, "Important") || !strings.Contains(v, "Other") {
		t.Fatalf("tabs:\n%s", v)
	}
	if !strings.Contains(v, "Ada") {
		t.Fatalf("row:\n%s", v)
	}
}

func TestEnterOpensThreadAndEscReturns(t *testing.T) {
	m := testModel(t)
	m.store = mail.Demo()
	m.screen = screenList
	next, _ := m.Update(listMsg{threads: mustList(t)})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = settle(t, next.(Model), cmd)
	if m.screen != screenThread {
		t.Fatalf("screen %d", m.screen)
	}
	if !strings.Contains(m.View(), "Notes from Tuesday") {
		t.Fatalf("thread:\n%s", m.View())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if m.screen != screenList {
		t.Fatalf("back %d", m.screen)
	}
}

func TestThreadEnterReplyAllAndDone(t *testing.T) {
	m := testModel(t)
	m.store = mail.Demo()
	m.screen = screenThread
	m.thread = mail.Thread{ID: "1", Subject: "Notes", Sender: "Ada Lovelace", To: "you@local", Body: "hello"}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.screen != screenCompose {
		t.Fatalf("compose %d", m.screen)
	}
	if !m.replyAll {
		t.Fatal("expected reply-all")
	}
	if !strings.Contains(m.View(), "Reply all") {
		t.Fatalf("title:\n%s", m.View())
	}
}

func TestVimScrollKeys(t *testing.T) {
	m := testModel(t)
	m.screen = screenThread
	m.thread = mail.Thread{Body: strings.Repeat("line\n", 40)}
	m.vp.Width, m.vp.Height = 40, 5
	m.vp.SetContent(m.thread.Body)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m = next.(Model)
	if m.vp.YOffset == 0 {
		t.Fatal("j should scroll down")
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	m = next.(Model)
	if m.vp.YOffset == 0 {
		t.Fatal("G should jump to bottom")
	}
}

func TestTabSwitchesSplit(t *testing.T) {
	m := testModel(t)
	m.store = mail.Demo()
	m.screen = screenList
	next, cmd := m.Update(listMsg{threads: mustList(t)})
	m = next.(Model)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = settle(t, next.(Model), cmd)
	if m.split != mail.Other {
		t.Fatalf("split %s", m.split)
	}
	if !strings.Contains(m.View(), "Store") {
		t.Fatalf("other:\n%s", m.View())
	}
}

func TestDoneRemovesFromImportant(t *testing.T) {
	m := testModel(t)
	store := mail.Demo()
	m.store = store
	m.screen = screenList
	next, _ := m.Update(listMsg{threads: mustList(t)})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	m = settle(t, next.(Model), cmd)
	if strings.Contains(m.View(), "Ada") {
		t.Fatalf("still listed:\n%s", m.View())
	}
}

func TestHelpAndCommand(t *testing.T) {
	m := testModel(t)
	m.screen = screenList
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(Model)
	if m.overlay != overlayHelp || !strings.Contains(m.View(), "reply all") {
		t.Fatalf("help:\n%s", m.View())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlK})
	m = next.(Model)
	if m.overlay != overlayCommand {
		t.Fatalf("command overlay %d", m.overlay)
	}
	if !strings.Contains(m.View(), "mark done") {
		t.Fatalf("palette:\n%s", m.View())
	}
}

func TestGoOtherChord(t *testing.T) {
	m := testModel(t)
	m.store = mail.Demo()
	m.screen = screenList
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'o'}})
	m = next.(Model)
	if m.split != mail.Other || cmd == nil {
		t.Fatalf("go other %s", m.split)
	}
}

func mustList(t *testing.T) []mail.Thread {
	t.Helper()
	list, err := mail.Demo().List(nil, mail.Important)
	if err != nil || list == nil {
		t.Fatal(err)
	}
	return list
}

func TestComposeSendsReplyAll(t *testing.T) {
	store := mail.Demo()
	m := testModel(t)
	m.store = store
	m.screen = screenCompose
	m.replyAll = true
	m.thread = mail.Thread{ID: "1", Sender: "Ada Lovelace", To: "you@local", Subject: "Notes"}
	m.compose.SetValue("looks good")
	next, cmd := m.handleCompose(tea.KeyMsg{}, "ctrl+enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected send")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if store.Last.Body != "looks good" || !store.Last.ReplyAll {
		t.Fatalf("%+v", store.Last)
	}
}

type denySend struct{ *mail.Memory }

func (denySend) Send(context.Context, mail.SendReq) error {
	return errors.New("nope")
}

func TestDraftPersistence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("IRIDIUM_CONFIG_DIR", dir)
	path := filepath.Join(dir, "draft.json")
	seed := []byte(`{"body":"keep this draft","thread_id":"1","reply_all":true,"forward":false}`)
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	m := New(config.Config{Demo: true}, theme.Monochrome(), mail.Demo(), true)
	m.width, m.height = 80, 24
	m.thread = mail.Thread{ID: "1", Subject: "Notes", Sender: "Ada Lovelace", To: "you@local", Body: "hello"}
	if m.status != "draft recovered" {
		t.Fatalf("status %q err %q", m.status, m.err)
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = next.(Model)
	if m.thread.ID != "" || !strings.Contains(m.View(), "New message") {
		t.Fatalf("list compose:\n%s", m.View())
	}
	got := readDraftFile(t, path)
	if got.Body != "keep this draft" || !got.ReplyAll {
		t.Fatalf("new message clobbered %#v", got)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	got = readDraftFile(t, path)
	if got.Body != "keep this draft" {
		t.Fatalf("escape clobbered %#v", got)
	}
	m.screen = screenThread
	m.thread = mail.Thread{ID: "1", Subject: "Notes", Sender: "Ada Lovelace", To: "you@local", Body: "original body"}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = next.(Model)
	if !strings.Contains(m.compose.Value(), "----------") || !strings.Contains(m.compose.Value(), "original body") {
		t.Fatalf("forward template %q", m.compose.Value())
	}
	got = readDraftFile(t, path)
	if got.Body != "keep this draft" || got.Forward {
		t.Fatalf("forward template overwrote %#v", got)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	m.screen = screenThread
	m.thread = mail.Thread{ID: "1", Subject: "Notes", Sender: "Ada Lovelace", To: "you@local", Body: "hello"}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if m.compose.Value() != "keep this draft" {
		t.Fatalf("restored %q", m.compose.Value())
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		if strings.Contains(e.Name(), ".draft-") {
			t.Fatalf("temp left behind %s", e.Name())
		}
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("matching discard: %v", err)
	}
	fwd := []byte(`{"body":"fwd body","thread_id":"1","reply_all":false,"forward":true}`)
	if err := os.WriteFile(path, fwd, 0o600); err != nil {
		t.Fatal(err)
	}
	m.screen = screenThread
	m.thread = mail.Thread{ID: "1", Subject: "Notes", Sender: "Ada Lovelace", To: "you@local", Body: "original body"}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = next.(Model)
	if m.compose.Value() != "fwd body" {
		t.Fatalf("forward draft %q", m.compose.Value())
	}
	next, cmd := m.sendReply(false)
	m = next.(Model)
	if cmd == nil {
		t.Fatal("send")
	}
	if _, ok := cmd().(statusMsg); !ok {
		t.Fatal("expected sent")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("successful send left draft: %v", err)
	}
	if err := os.WriteFile(path, fwd, 0o600); err != nil {
		t.Fatal(err)
	}
	m.store = denySend{mail.Demo()}
	m.screen = screenThread
	m.thread = mail.Thread{ID: "1", Subject: "Notes", Sender: "Ada Lovelace", To: "you@local", Body: "original body"}
	m.replyAll = false
	m.forward = true
	next, cmd = m.sendReply(false)
	m = next.(Model)
	msg := cmd()
	if s, ok := msg.(statusMsg); !ok || !strings.Contains(string(s), "nope") {
		t.Fatalf("failed send %#v", msg)
	}
	got = readDraftFile(t, path)
	if got.Body != "fwd body" {
		t.Fatalf("failed send removed %#v", got)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken := New(config.Config{Demo: true}, theme.Monochrome(), mail.Demo(), true)
	if broken.err != "draft file is corrupt" {
		t.Fatalf("err %q", broken.err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("corrupt draft removed", err)
	}
}

func readDraftFile(t *testing.T, path string) draftFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var d draftFile
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	return d
}
