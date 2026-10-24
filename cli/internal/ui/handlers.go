package ui

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/keys"
	"iridium/internal/mail"
)

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := keys.Normalize(msg.String())
	if k == keys.Quit {
		return m, tea.Quit
	}
	if m.overlay != overlayNone {
		return m.handleOverlay(msg, k)
	}
	if k == keys.Help {
		m.overlay = overlayHelp
		return m, nil
	}
	if k == keys.Command && m.screen != screenCompose {
		m.overlay = overlayCommand
		m.cmdQuery = ""
		m.cmdIdx = 0
		return m, nil
	}
	if m.gChord {
		return m.handleGo(k)
	}
	switch m.screen {
	case screenSignIn:
		if k == keys.Open || k == "a" {
			m.authing = true
			m.err = ""
			return m, m.doAuth()
		}
	case screenList:
		return m.handleList(k)
	case screenThread:
		return m.handleThread(k)
	case screenCompose:
		return m.handleCompose(msg, k)
	}
	return m, nil
}

func (m Model) handleOverlay(msg tea.KeyMsg, k string) (tea.Model, tea.Cmd) {
	switch m.overlay {
	case overlayHelp:
		if k == keys.Back || k == keys.Help {
			m.overlay = overlayNone
		}
		return m, nil
	case overlayCommand:
		return m.handleCommand(msg, k)
	case overlaySearch:
		if k == keys.Back {
			m.overlay = overlayNone
			m.searchQ = ""
			return m, nil
		}
		if k == keys.Open {
			m.overlay = overlayNone
			return m, nil
		}
		if k == "backspace" {
			if m.searchQ != "" {
				m.searchQ = m.searchQ[:len(m.searchQ)-1]
			}
			return m, nil
		}
		if len(msg.Runes) == 1 && msg.Type == tea.KeyRunes {
			m.searchQ += string(msg.Runes)
		}
		return m, nil
	case overlayPrompt:
		if k == keys.Back {
			m.overlay = overlayNone
			return m, nil
		}
		if k == keys.Open {
			m.overlay = overlayNone
			m.status = m.promptTo + " " + m.prompt
			return m, nil
		}
		if k == "backspace" && m.prompt != "" {
			m.prompt = m.prompt[:len(m.prompt)-1]
			return m, nil
		}
		if len(msg.Runes) == 1 && msg.Type == tea.KeyRunes {
			m.prompt += string(msg.Runes)
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleGo(k string) (tea.Model, tea.Cmd) {
	m.gChord = false
	if k == "g" && m.screen == screenThread {
		m.tview.selectFirst()
		return m, nil
	}
	dest := map[string]mail.Split{
		keys.GoInbox:     mail.Important,
		keys.GoOther:     mail.Other,
		keys.GoStarred:   mail.Starred,
		keys.GoDrafts:    mail.Drafts,
		keys.GoSent:      mail.Sent,
		keys.GoDone:      mail.Done,
		keys.GoReminders: mail.Reminders,
		keys.GoMuted:     mail.Muted,
		keys.GoAll:       mail.All,
		keys.GoSpam:      mail.SpamBox,
		keys.GoTrash:     mail.TrashBox,
	}
	if split, ok := dest[k]; ok {
		return m.goSplit(split)
	}
	return m, nil
}

func (m Model) goSplit(split mail.Split) (tea.Model, tea.Cmd) {
	m.split = split
	m.cursor = 0
	m.screen = screenList
	m.overlay = overlayNone
	return m, m.loadList
}

func (m Model) handleList(k string) (tea.Model, tea.Cmd) {
	switch k {
	case keys.Next, "down":
		if m.cursor < len(m.visible())-1 {
			m.cursor++
		}
	case keys.Prev, "up":
		if m.cursor > 0 {
			m.cursor--
		}
	case keys.SelectDown:
		m.toggleSelect()
		if m.cursor < len(m.visible())-1 {
			m.cursor++
		}
	case keys.SelectUp:
		m.toggleSelect()
		if m.cursor > 0 {
			m.cursor--
		}
	case keys.Select:
		m.toggleSelect()
	case keys.SelectAll:
		for _, t := range m.visible() {
			m.selected[t.ID] = true
		}
	case keys.NextSplit:
		if m.split == mail.Important {
			return m.goSplit(mail.Other)
		}
		return m.goSplit(mail.Important)
	case keys.PrevSplit:
		if m.split == mail.Other {
			return m.goSplit(mail.Important)
		}
		return m.goSplit(mail.Other)
	case keys.Open:
		if cur := m.current(); cur != nil {
			return m, m.loadThread(cur.ID)
		}
	case keys.Go:
		m.gChord = true
	case keys.Done:
		return m.act(mail.ActDone)
	case keys.NotDone:
		return m.act(mail.ActUndone)
	case keys.Star:
		return m.act(mail.ActStar)
	case keys.ReadUnread:
		if cur := m.current(); cur != nil && cur.Unread {
			return m.act(mail.ActRead)
		}
		return m.act(mail.ActUnread)
	case keys.Trash:
		return m.act(mail.ActTrash)
	case keys.Spam:
		return m.act(mail.ActSpam)
	case keys.Mute:
		return m.act(mail.ActMute)
	case keys.Remind:
		return m.act(mail.ActRemind)
	case keys.Unsubscribe:
		return m.act(mail.ActUnsub)
	case keys.Undo:
		return m, m.undoCmd()
	case keys.Search:
		m.overlay = overlaySearch
	case keys.Compose:
		m.openNew()
	case keys.Label:
		return m.openPrompt("label")
	case keys.RemoveLabel, keys.RemoveNext, keys.RemovePrev, keys.RemoveAll:
		m.status = "label removed"
	case keys.Move:
		return m.openPrompt("move")
	case keys.FilterUnread:
		return m.toggleFilter("unread")
	case keys.FilterStarred:
		return m.toggleFilter("starred")
	case keys.FilterImp:
		return m.toggleFilter("important")
	case keys.FilterNoReply:
		m.status = "no reply"
	case keys.Back:
		m.selected = map[string]bool{}
		m.searchQ = ""
		m.filter = ""
	}
	return m, nil
}

func (m Model) handleThread(k string) (tea.Model, tea.Cmd) {
	if k != "a" {
		m.status = ""
	}
	m.sizeThread()
	switch k {
	case keys.Back:
		m.leaveThread()
		m.screen = screenList
		return m, m.loadList
	case keys.Open:
		m.openCompose(true, false)
		return m, nil
	case keys.Reply:
		m.openCompose(false, false)
		return m, nil
	case keys.Forward:
		m.openCompose(false, true)
		return m, nil
	case keys.Done:
		return m.act(mail.ActDone)
	case keys.NotDone:
		return m.act(mail.ActUndone)
	case keys.Star:
		return m.act(mail.ActStar)
	case keys.ReadUnread:
		return m.act(mail.ActRead)
	case keys.Trash:
		return m.act(mail.ActTrash)
	case keys.Spam:
		return m.act(mail.ActSpam)
	case keys.Mute:
		return m.act(mail.ActMute)
	case keys.Remind:
		return m.act(mail.ActRemind)
	case keys.Undo:
		return m, m.undoCmd()
	case keys.Compose:
		m.openNew()
		return m, nil
	case keys.Unsubscribe:
		return m.act(mail.ActUnsub)
	case keys.Search:
		m.overlay = overlaySearch
		return m, nil
	case keys.Label:
		return m.openPrompt("label")
	case keys.Move:
		return m.openPrompt("move")
	case keys.Go:
		m.gChord = true
		return m, nil
	case "G":
		m.tview.selectLast()
	case keys.SpaceDown, keys.PageDown, "pgdown":
		m.tview.scrollInner(max(1, m.tview.height))
	case keys.SpaceUp, keys.PageUp, "pgup":
		m.tview.scrollInner(-max(1, m.tview.height))
	case keys.HalfDown:
		m.tview.scrollInner(max(1, m.tview.height/2))
	case keys.HalfUp:
		m.tview.scrollInner(-max(1, m.tview.height/2))
	case keys.ScrollDown, "down":
		m.tview.next()
	case keys.ScrollUp, "up":
		m.tview.prev()
	case keys.NextMsg:
		m.tview.next()
	case keys.PrevMsg:
		m.tview.prev()
	case "a":
		return m.saveFocusAttachment()
	}
	return m, nil
}

func (m Model) saveFocusAttachment() (tea.Model, tea.Cmd) {
	s := mail.Sanitizer{}
	att, ok := m.tview.attachment()
	if !ok {
		m.status = "no attachments"
		return m, nil
	}
	dir := os.Getenv("IRIDIUM_DOWNLOAD_DIR")
	if dir == "" {
		dir = filepath.Join(os.TempDir(), "iridium-downloads")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		m.status = s.String(err.Error())
		return m, nil
	}
	name := s.Filename(att.Filename)
	if name == "." || name == ".." {
		m.status = "attachment empty"
		return m, nil
	}
	f, path, err := openExclusive(dir, name)
	if err != nil {
		m.status = s.String(err.Error())
		return m, nil
	}
	n, err := writeAttachment(m.store, att, f)
	f.Close()
	if err != nil {
		os.Remove(path)
		if strings.Contains(strings.ToLower(err.Error()), "base64") {
			m.status = s.String(err.Error())
			return m, nil
		}
		m.status = "attachment download failed"
		return m, nil
	}
	if n == 0 {
		os.Remove(path)
		if att.Size > 0 {
			m.status = "attachment download failed"
		} else {
			m.status = "attachment empty"
		}
		return m, nil
	}
	m.status = s.String("saved " + path)
	return m, nil
}

type attachmentWriter interface {
	WriteAttachment(ctx context.Context, messageID, attachmentID string, w io.Writer) error
}

func writeAttachment(store mail.Store, att mail.Attachment, w io.Writer) (int64, error) {
	if len(att.Data) > 0 {
		n, err := w.Write(att.Data)
		return int64(n), err
	}
	if att.AttachmentID == "" {
		return 0, nil
	}
	aw, ok := store.(attachmentWriter)
	if !ok {
		return 0, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cw := &countingWriter{w: w}
	if err := aw.WriteAttachment(ctx, att.MessageID, att.AttachmentID, cw); err != nil {
		return cw.n, err
	}
	return cw.n, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func openExclusive(dir, name string) (*os.File, string, error) {
	for n := 1; n < 10000; n++ {
		cand := name
		if n > 1 {
			ext := filepath.Ext(name)
			cand = strings.TrimSuffix(name, ext) + "-" + strconv.Itoa(n) + ext
		}
		path := filepath.Join(dir, cand)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0o600)
		if err == nil {
			return f, path, nil
		}
		if os.IsExist(err) {
			continue
		}
		return nil, "", err
	}
	return nil, "", os.ErrExist
}

func (m Model) handleCompose(msg tea.KeyMsg, k string) (tea.Model, tea.Cmd) {
	if k == keys.Back {
		if m.thread.ID != "" {
			m.screen = screenThread
		} else {
			m.screen = screenList
		}
		m.compose.Blur()
		return m, nil
	}
	if k == keys.Send || k == keys.SendDone {
		return m.sendReply(k == keys.SendDone)
	}
	var cmd tea.Cmd
	m.compose, cmd = m.compose.Update(msg)
	return m, cmd
}

func (m Model) sendReply(andDone bool) (tea.Model, tea.Cmd) {
	body := m.compose.Value()
	th := m.thread
	to, cc := m.composeRecipients()
	subj := th.Subject
	if m.forward && subj != "" && !hasPrefixFold(subj, "fwd:") {
		subj = "Fwd: " + subj
	} else if subj != "" && !hasPrefixFold(subj, "re:") {
		subj = "Re: " + subj
	}
	req := mail.SendReq{ThreadID: th.ID, To: to, Cc: cc, Subject: subj, Body: body, ReplyAll: m.replyAll, AndDone: andDone}.Clean()
	m.compose.SetValue("")
	m.draftKey = ""
	m.compose.Blur()
	if m.thread.ID != "" {
		m.screen = screenThread
	} else {
		m.screen = screenList
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := m.store.Send(ctx, req); err != nil {
			return statusMsg(err.Error())
		}
		return statusMsg("sent")
	}
}

func hasPrefixFold(s, p string) bool {
	return strings.HasPrefix(strings.ToLower(s), strings.ToLower(p))
}

func (m *Model) openCompose(replyAll, forward bool) {
	m.replyAll = replyAll
	m.forward = forward
	key := m.composeKey()
	m.screen = screenCompose
	if m.draftKey == key {
		m.compose.Focus()
		return
	}
	switch {
	case forward:
		body := m.thread.Body
		if msg := m.tview.selected(); msg.CardText() != "" {
			body = msg.CardText()
		}
		m.compose.SetValue("\n\n----------\n" + body)
	case m.thread.ID != "" && len(m.tview.msgs) > 0:
		m.compose.SetValue(m.tview.quoteSelected())
	default:
		m.compose.SetValue("")
	}
	m.draftKey = key
	m.caretHome()
	m.compose.Focus()
}

func (m *Model) openNew() {
	m.leaveThread()
	m.replyAll = false
	m.forward = false
	m.screen = screenCompose
	if m.draftKey != "new" {
		m.compose.SetValue("")
		m.draftKey = "new"
	}
	m.caretHome()
	m.compose.Focus()
}

func (m Model) composeKey() string {
	if m.thread.ID == "" || len(m.tview.msgs) == 0 {
		return "new"
	}
	kind := "reply"
	switch {
	case m.forward:
		kind = "fwd"
	case m.replyAll:
		kind = "replyall"
	}
	return kind + "|" + m.thread.ID + "|" + m.tview.selected().ID
}

func (m *Model) caretHome() {
	for m.compose.Line() > 0 {
		m.compose.CursorUp()
	}
	m.compose.CursorStart()
}

func (m Model) act(a mail.Action) (tea.Model, tea.Cmd) {
	if ids := m.targetIDs(); len(ids) > 0 {
		m.lastID = ids[0]
		m.lastAct = a
	}
	if m.screen == screenThread && a == mail.ActDone {
		m.leaveThread()
		m.screen = screenList
	}
	return m, m.modify(a)
}

func (m *Model) toggleSelect() {
	if cur := m.current(); cur != nil {
		m.selected[cur.ID] = !m.selected[cur.ID]
	}
}

func (m Model) toggleFilter(name string) (tea.Model, tea.Cmd) {
	if m.filter == name {
		m.filter = ""
	} else {
		m.filter = name
	}
	m.cursor = 0
	return m, nil
}

func (m Model) openPrompt(kind string) (tea.Model, tea.Cmd) {
	m.overlay = overlayPrompt
	m.promptTo = kind
	m.prompt = ""
	return m, nil
}
