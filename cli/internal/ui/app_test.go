package ui

import (
	"encoding/base64"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/config"
	"iridium/internal/mail"
	"iridium/internal/theme"
)

func testModel() Model {
	m := New(config.Config{Demo: true}, theme.Monochrome(), mail.Demo(), false)
	m.width, m.height = 80, 24
	return m
}

func TestSignInCentered(t *testing.T) {
	m := testModel()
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
	m := testModel()
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected auth cmd")
	}
	next, cmd = m.Update(cmd())
	m = next.(Model)
	if cmd != nil {
		next, _ = m.Update(cmd())
		m = next.(Model)
	}
	v := m.View()
	if !strings.Contains(v, "Important") || !strings.Contains(v, "Other") {
		t.Fatalf("tabs:\n%s", v)
	}
	if !strings.Contains(v, "Ada") {
		t.Fatalf("row:\n%s", v)
	}
}

func TestEnterOpensThreadAndEscReturns(t *testing.T) {
	m := testModel()
	m.store = mail.Demo()
	m.screen = screenList
	next, _ := m.Update(listMsg{threads: mustList(t)})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("open")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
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
	m := testModel()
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
	m := testModel()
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
	m := testModel()
	m.store = mail.Demo()
	m.screen = screenList
	next, cmd := m.Update(listMsg{threads: mustList(t)})
	m = next.(Model)
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("tab should reload")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if m.split != mail.Other {
		t.Fatalf("split %s", m.split)
	}
	if !strings.Contains(m.View(), "Store") {
		t.Fatalf("other:\n%s", m.View())
	}
}

func TestDoneRemovesFromImportant(t *testing.T) {
	m := testModel()
	store := mail.Demo()
	m.store = store
	m.screen = screenList
	next, _ := m.Update(listMsg{threads: mustList(t)})
	m = next.(Model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("done")
	}
	next, cmd = m.Update(cmd())
	m = next.(Model)
	if cmd != nil {
		next, _ = m.Update(cmd())
		m = next.(Model)
	}
	if strings.Contains(m.View(), "Ada") {
		t.Fatalf("still listed:\n%s", m.View())
	}
}

func TestHelpAndCommand(t *testing.T) {
	m := testModel()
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
	m := testModel()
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

func TestNewComposeEditsRecipient(t *testing.T) {
	store := mail.Demo()
	m := testModel()
	m.store = store
	m.screen = screenList
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	m = next.(Model)
	if m.screen != screenCompose || m.composeTo != "" || m.composeFocus != fieldTo {
		t.Fatalf("new compose to %q focus %d", m.composeTo, m.composeFocus)
	}
	for _, r := range []rune("ada@x") {
		next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = next.(Model)
	}
	m.compose.SetValue("hello")
	next, cmd := m.handleCompose(tea.KeyMsg{}, "ctrl+enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatalf("status %q", m.status)
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	if !strings.Contains(store.Last.To, "ada@x") || store.Last.Body != "hello" || store.Last.ThreadID != "" {
		t.Fatalf("%+v", store.Last)
	}
}

func TestReplyAllFillsRecipientsAndThreads(t *testing.T) {
	store := mail.Demo()
	m := testModel()
	m.store = store
	m.screen = screenThread
	m.selfEmail = "you@local"
	m.thread = mail.Thread{
		ID:         "1",
		Sender:     "Ada Lovelace <ada@x>",
		To:         "You <you@local>, Bob <bob@y>",
		Cc:         "Cara <cara@z>",
		Subject:    "Notes",
		MessageID:  "<m1@x>",
		References: "<root@x>",
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if !strings.Contains(m.View(), "Reply all") {
		t.Fatalf("title:\n%s", m.View())
	}
	if !strings.Contains(m.composeTo, "ada@x") || strings.Contains(m.composeCc, "you@local") || !strings.Contains(m.composeCc, "bob@y") {
		t.Fatalf("to %q cc %q", m.composeTo, m.composeCc)
	}
	m.compose.SetValue("ok")
	next, cmd := m.handleCompose(tea.KeyMsg{}, "ctrl+enter")
	m = next.(Model)
	if cmd == nil {
		t.Fatal(m.status)
	}
	next, _ = m.Update(cmd())
	_ = next
	if store.Last.InReplyTo != "<m1@x>" || !strings.Contains(store.Last.References, "<root@x>") || store.Last.ThreadID != "1" {
		t.Fatalf("%+v", store.Last)
	}
}

func TestForwardDoesNotSendWithoutRecipient(t *testing.T) {
	store := mail.Demo()
	m := testModel()
	m.store = store
	m.screen = screenThread
	m.thread = mail.Thread{ID: "1", Sender: "Ada <ada@x>", Subject: "Notes", Body: "hello"}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	m = next.(Model)
	if m.composeTo != "" || !strings.HasPrefix(m.composeSubj, "Fwd:") {
		t.Fatalf("to %q subj %q", m.composeTo, m.composeSubj)
	}
	next, cmd := m.handleCompose(tea.KeyMsg{}, "ctrl+enter")
	m = next.(Model)
	if cmd != nil || m.status != "need a recipient" || store.Last.Body != "" {
		t.Fatalf("status %q last %+v", m.status, store.Last)
	}
}

func TestPasteImageAttaches(t *testing.T) {
	m := testModel()
	m.screen = screenCompose
	m.composeFocus = fieldBody
	png := []byte{0x89, 'P', 'N', 'G'}
	payload := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	next, _ := m.handleCompose(tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune(payload)}, "["+payload+"]")
	m = next.(Model)
	if len(m.attachments) != 1 || !m.attachments[0].Inline || m.attachments[0].Filename != "pasted.png" {
		t.Fatalf("%+v", m.attachments)
	}
	if strings.Contains(m.compose.Value(), "data:image") {
		t.Fatal("data url landed in the body")
	}
}

func TestComposeSendsReplyAll(t *testing.T) {
	store := mail.Demo()
	m := testModel()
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
