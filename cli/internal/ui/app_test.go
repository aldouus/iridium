package ui

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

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

func TestThreadIsCenteredLetter(t *testing.T) {
	m := testModel()
	m.screen = screenThread
	m.width, m.height = 120, 40
	m.thread = mail.Thread{Subject: "Notes from Tuesday", Sender: "Ada Lovelace", Body: "hello from the page"}
	m = m.layoutThreadViewport()
	v := m.View()
	if !strings.Contains(v, "Notes from Tuesday") || !strings.Contains(v, "hello from the page") {
		t.Fatalf("missing letter:\n%s", v)
	}
	if !strings.Contains(v, "│") {
		t.Fatalf("no frame:\n%s", v)
	}
	for _, ln := range strings.Split(v, "\n") {
		if strings.Contains(ln, "│") && !strings.HasPrefix(ln, " ") {
			t.Fatalf("frame is not centered: %q", ln)
		}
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

func TestLightPageDimsGray(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	lipgloss.SetHasDarkBackground(false)
	t.Cleanup(func() {
		lipgloss.SetColorProfile(prev)
		lipgloss.SetHasDarkBackground(true)
	})
	m := testModel()
	m.width, m.height = 80, 24
	m.thread = mail.Thread{Subject: "Hi", Sender: "Ada <ada@x>", To: "you@local", Body: "hello"}
	doc := m.threadDocument()
	if strings.Contains(doc, "22;22;22") {
		t.Fatal("dim wash is nearly black")
	}
	if !strings.Contains(doc, "211;211;211") && !strings.Contains(doc, "212;212;212") {
		t.Fatalf("expected light gray dim, got:\n%s", doc)
	}
	if !strings.Contains(doc, "26;26;26") {
		t.Fatal("body text is not dark")
	}
	widths := map[int]struct{}{}
	for _, ln := range strings.Split(doc, "\n") {
		widths[lipgloss.Width(ln)] = struct{}{}
	}
	if len(widths) != 1 {
		t.Fatalf("frame lines are not one width: %v", widths)
	}
}

func TestPreviewReflowsToWindow(t *testing.T) {
	body := "Join: https://teams.microsoft.com/meet/" + strings.Repeat("a", 90) + "\n" +
		"id\t181\t437\t516\n" +
		"Need help?<https://aka.ms/" + strings.Repeat("b", 140) + ">"
	for _, width := range []int{48, 80, 120} {
		m := testModel()
		m.width, m.height = width, 28
		m.screen = screenThread
		m.thread = mail.Thread{
			Subject: "Meet", Sender: "Pat <p@x>", To: "you@local", Body: body,
			Attachments: []mail.Attachment{{Filename: "invite.ics"}},
		}
		m = m.layoutThreadViewport()
		for i, ln := range strings.Split(m.View(), "\n") {
			if n := ansi.StringWidth(ln); n > width {
				t.Fatalf("width %d line %d is %d cells", width, i, n)
			}
		}
		var col int
		seen := false
		for _, ln := range strings.Split(m.threadDocument(), "\n") {
			plain := stripANSI(ln)
			at := strings.Index(plain, "│")
			if at < 0 {
				continue
			}
			if !seen {
				col, seen = at, true
				continue
			}
			if at != col {
				t.Fatalf("width %d border moved from %d to %d\n%s", width, col, at, plain)
			}
		}
		if !seen {
			t.Fatalf("width %d has no frame", width)
		}
	}
}

func TestPreviewOutlineIsClosed(t *testing.T) {
	m := testModel()
	m.width, m.height = 100, 30
	m.theme = theme.MonochromeLight()
	m.styles = m.theme.Styles()
	url := "https://ex.test/" + strings.Repeat("a", 90)
	m.thread = mail.Thread{
		Subject: "Notes", Sender: "Ada <ada@x>", To: "you@local",
		Body: "see " + url, Attachments: []mail.Attachment{{Filename: "notes.txt"}},
	}
	doc := m.threadDocument()
	var widths []int
	for _, ln := range strings.Split(doc, "\n") {
		plain := stripANSI(ln)
		if strings.Contains(plain, "┌") || strings.Contains(plain, "│") || strings.Contains(plain, "└") {
			widths = append(widths, visibleWidth(ln))
		}
	}
	if len(widths) < 3 {
		t.Fatalf("frame missing\n%s", doc)
	}
	for _, w := range widths[1:] {
		if w != widths[0] {
			t.Fatalf("outline widths %v", widths)
		}
	}
	plain := stripANSI(doc)
	if !strings.Contains(plain, "To") || !strings.Contains(plain, "you@local") || !strings.Contains(plain, "From") {
		t.Fatal("header not separated")
	}
	if strings.Count(doc, "\x1b]8;;"+url+"\x1b\\") < 2 {
		t.Fatal("wrapped link is only marked on the first line")
	}
	if !strings.HasPrefix(stripANSI(strings.Split(doc, "\n")[0]), " ") {
		t.Fatal("frame is not centered on the dimmed page")
	}
}

func TestAttachmentSave(t *testing.T) {
	dir := t.TempDir()
	m := testModel()
	m.width, m.height = 80, 24
	m.screen = screenThread
	m.saveDir = dir
	m.thread = mail.Thread{Subject: "Hi", Body: "x", Attachments: []mail.Attachment{{Filename: "note.txt", Data: []byte("hello")}}}
	m = m.layoutThreadViewport()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if m.fileIdx != 0 {
		t.Fatalf("file %d", m.fileIdx)
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if cmd == nil {
		t.Fatal("expected download")
	}
	next, _ = m.Update(cmd())
	m = next.(Model)
	got, err := os.ReadFile(filepath.Join(dir, "note.txt"))
	if err != nil || string(got) != "hello" || !strings.Contains(m.status, "saved") {
		t.Fatalf("status %q err %v got %q", m.status, err, got)
	}
}

func TestPreviewFrameMatchesEmail(t *testing.T) {
	m := testModel()
	m.width, m.height = 100, 40
	m.screen = screenThread
	m.thread = mail.Thread{Subject: "Hi", Sender: "Ada <ada@x>", Body: "one line"}
	doc := m.threadDocument()
	top, bot := -1, -1
	for i, ln := range strings.Split(doc, "\n") {
		plain := stripANSI(ln)
		if top < 0 && strings.Contains(plain, "┌") {
			top = i
		}
		if strings.Contains(plain, "└") {
			bot = i
		}
	}
	if top < 0 || bot <= top || bot-top > 14 {
		t.Fatalf("short frame %d..%d\n%s", top, bot, doc)
	}
	m.thread.Body = strings.Repeat("line of the letter\n", 80)
	m = m.layoutThreadViewport()
	if strings.Contains(stripANSI(m.vp.View()), "└") {
		t.Fatal("long email should overflow the page instead of ending inside it")
	}
	m.vp.GotoBottom()
	if !strings.Contains(stripANSI(m.vp.View()), "└") {
		t.Fatal("page scroll should reach the end of the frame")
	}
}

func TestComposeFrameIsTopAligned(t *testing.T) {
	m := testModel()
	m.width, m.height = 120, 40
	m.screen = screenCompose
	m.composeFocus = fieldTo
	v := m.View()
	if !strings.Contains(v, "Bcc") || !strings.Contains(v, "From") {
		t.Fatalf("headers:\n%s", v)
	}
	idx := -1
	for i, ln := range strings.Split(v, "\n") {
		plain := stripANSI(ln)
		if strings.Contains(plain, "┌") {
			idx = i
			if !strings.HasPrefix(plain, " ") {
				t.Fatalf("not centered: %q", plain)
			}
			break
		}
	}
	if idx < 0 || idx > 1 {
		t.Fatalf("frame not top aligned, line %d\n%s", idx, v)
	}
}

func TestFromCyclesAliases(t *testing.T) {
	m := testModel()
	m.screen = screenCompose
	m.composeFocus = fieldFrom
	m.aliases = []mail.Alias{{Name: "A", Email: "a@x"}, {Name: "B", Email: "b@y"}}
	m.composeFrom = m.aliases[0].Format()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'z'}})
	m = next.(Model)
	if strings.Contains(m.composeFrom, "z") {
		t.Fatalf("from stayed editable: %q", m.composeFrom)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = next.(Model)
	if mail.EmailOf(m.composeFrom) != "b@y" {
		t.Fatalf("from %q", m.composeFrom)
	}
	if !strings.Contains(m.View(), "b@y") {
		t.Fatal("menu missing")
	}
}

func TestRecipientCompletesFromContacts(t *testing.T) {
	m := testModel()
	m.screen = screenCompose
	m.composeFocus = fieldTo
	m.list = []mail.Thread{{Sender: "Ada Lovelace <ada@analytical.engine>", Subject: "Notes"}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ada")})
	m = next.(Model)
	if len(m.composeSuggest) != 1 || m.composeTo != "ada" {
		t.Fatalf("to %q suggest %+v", m.composeTo, m.composeSuggest)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m = next.(Model)
	if !strings.Contains(m.composeTo, "ada@analytical.engine") {
		t.Fatalf("completed %q", m.composeTo)
	}
	m.composeFocus = fieldBcc
	m.composeBcc = ""
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("ada")})
	m = next.(Model)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(Model)
	if !strings.Contains(m.composeBcc, "ada@analytical.engine") {
		t.Fatalf("bcc %q", m.composeBcc)
	}
}
