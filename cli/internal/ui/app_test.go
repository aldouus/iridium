package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/config"
	"iridium/internal/mail"
	"iridium/internal/theme"
)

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
	m := testModel(t)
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
	m := testModel(t)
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
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(Model)
	m.height = 16
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	m = next.(Model)
	if strings.Contains(m.View(), "send + done") {
		t.Fatalf("small help should page away send:\n%s", m.View())
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'G'}})
	m = next.(Model)
	if !strings.Contains(m.View(), "send + done") {
		t.Fatalf("scrolled help missing send:\n%s", m.View())
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = next.(Model)
	if cmd != nil || m.overlay != overlayHelp {
		t.Fatal("q in help should not quit")
	}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd == nil {
		t.Fatal("ctrl+c from help")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected QuitMsg from help")
	}
}

func TestDemoSignedStartsOnList(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	m := New(config.Config{Demo: true}, theme.Monochrome(), mail.Demo(), true)
	m.width, m.height = 80, 24
	if m.screen != screenList {
		t.Fatalf("screen %d", m.screen)
	}
	if strings.Contains(m.View(), "Sign in to read your mail.") {
		t.Fatalf("demo should skip sign-in:\n%s", m.View())
	}
	if !strings.Contains(m.View(), "Loading list") {
		t.Fatalf("expected loading:\n%s", m.View())
	}
	next, _ := m.Update(listMsg{threads: mustList(t)})
	m = next.(Model)
	v := m.View()
	if !strings.Contains(v, "Ada") {
		t.Fatalf("list:\n%s", v)
	}
	ada := strings.Index(v, "Ada Lovelace")
	grace := strings.Index(v, "Grace Hopper")
	if ada < 0 || grace < 0 || strings.Count(v[ada:grace], "\n") != 1 {
		t.Fatalf("list rows wrapped:\n%s", v)
	}
}

func TestQQuitsFromListNotSearch(t *testing.T) {
	m := testModel(t)
	m.screen = screenList
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd == nil {
		t.Fatal("expected quit")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("expected QuitMsg")
	}
	m.overlay = overlaySearch
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	m = next.(Model)
	if cmd != nil {
		t.Fatal("q in search should type")
	}
	if m.searchQ != "q" {
		t.Fatalf("search %q", m.searchQ)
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
