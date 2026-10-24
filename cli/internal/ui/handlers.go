package ui

import (
	"context"
	"strings"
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
		return m.handlePrompt(msg, k)
	case overlayRemind:
		return m.handleRemind(k)
	}
	return m, nil
}

func (m Model) handleGo(k string) (tea.Model, tea.Cmd) {
	m.gChord = false
	if k == "g" && m.screen == screenThread {
		m.vp.GotoTop()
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
		return m.openRemind()
	case keys.Unsubscribe:
		return m.act(mail.ActUnsub)
	case keys.Undo:
		return m, m.undoCmd()
	case keys.Search:
		m.overlay = overlaySearch
	case keys.Compose:
		return m.openNewMessage()
	case keys.Label:
		return m.openPrompt("label")
	case keys.RemoveLabel:
		return m.removeLabels(false, 0)
	case keys.RemoveNext:
		return m.removeLabels(false, 1)
	case keys.RemovePrev:
		return m.removeLabels(false, -1)
	case keys.RemoveAll:
		return m.removeLabels(true, 0)
	case keys.Move:
		return m.openPrompt("move")
	case keys.FilterUnread:
		return m.toggleFilter("unread")
	case keys.FilterStarred:
		return m.toggleFilter("starred")
	case keys.FilterImp:
		return m.toggleFilter("important")
	case keys.ReplyAllKey:
		return m.openReplyAll()
	case keys.Back:
		m.selected = map[string]bool{}
		m.searchQ = ""
		m.filter = ""
	}
	return m, nil
}

func (m Model) handleThread(k string) (tea.Model, tea.Cmd) {
	switch k {
	case keys.Back:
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
		return m.openRemind()
	case keys.Undo:
		return m, m.undoCmd()
	case keys.Compose:
		m.openCompose(false, false)
		return m, nil
	case keys.Search:
		m.overlay = overlaySearch
		return m, nil
	case keys.Label:
		return m.openPrompt("label")
	case keys.Move:
		return m.openPrompt("move")
	case keys.RemoveLabel, keys.RemoveNext, keys.RemovePrev:
		return m.removeLabels(false, 0)
	case keys.RemoveAll:
		return m.removeLabels(true, 0)
	case keys.ReplyAllKey:
		m.openCompose(true, false)
		return m, nil
	case keys.Go:
		m.gChord = true
		return m, nil
	case "G":
		m.vp.GotoBottom()
	case keys.SpaceDown:
		m.vp.ScrollDown(m.vp.Height)
	case keys.SpaceUp:
		m.vp.ScrollUp(m.vp.Height)
	case keys.PageDown:
		m.vp.ScrollDown(m.vp.Height)
	case keys.PageUp:
		m.vp.ScrollUp(m.vp.Height)
	case keys.HalfDown:
		m.vp.ScrollDown(m.vp.Height / 2)
	case keys.HalfUp:
		m.vp.ScrollUp(m.vp.Height / 2)
	case keys.ScrollDown, "down":
		m.vp.LineDown(1)
	case keys.ScrollUp, "up":
		m.vp.LineUp(1)
	case keys.NextMsg, keys.Expand:
		m.vp.ScrollDown(8)
	case keys.PrevMsg, keys.ExpandAll:
		m.vp.ScrollUp(8)
	}
	return m, nil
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
	if k == keys.Send || k == keys.SendAlt || k == keys.SendDone {
		return m.sendReply(k == keys.SendDone)
	}
	if k == keys.NextSplit || k == "tab" {
		m.composeFocus = (m.composeFocus + 1) % 4
		m.syncComposeFocus()
		return m, nil
	}
	if k == keys.PrevSplit {
		m.composeFocus = (m.composeFocus + 3) % 4
		m.syncComposeFocus()
		return m, nil
	}
	if m.composeFocus != focusBody {
		return m.handleComposeHeader(msg, k)
	}
	var cmd tea.Cmd
	m.compose, cmd = m.compose.Update(msg)
	return m, cmd
}

func (m Model) handleComposeHeader(msg tea.KeyMsg, k string) (tea.Model, tea.Cmd) {
	if k == keys.Open {
		m.composeFocus++
		m.syncComposeFocus()
		return m, nil
	}
	field := m.composeHeader()
	if k == "backspace" && *field != "" {
		*field = (*field)[:len(*field)-1]
		return m, nil
	}
	if t := typedChars(msg, k); t != "" {
		*field += t
	}
	return m, nil
}

func (m *Model) composeHeader() *string {
	switch m.composeFocus {
	case focusCc:
		return &m.composeCc
	case focusSubject:
		return &m.composeSubj
	default:
		return &m.composeTo
	}
}

func (m *Model) syncComposeFocus() {
	if m.composeFocus == focusBody {
		m.compose.Focus()
		return
	}
	m.compose.Blur()
}

func (m Model) sendReply(andDone bool) (tea.Model, tea.Cmd) {
	body := m.compose.Value()
	th := m.thread
	to, cc := strings.TrimSpace(m.composeTo), strings.TrimSpace(m.composeCc)
	subj := strings.TrimSpace(m.composeSubj)
	if to == "" && cc == "" {
		to, cc = mail.Recipients(th, m.replyAll)
		if m.forward {
			to = ""
		}
	}
	if subj == "" {
		subj = th.Subject
		if m.forward && subj != "" && !hasPrefixFold(subj, "fwd:") {
			subj = "Fwd: " + subj
		} else if subj != "" && !hasPrefixFold(subj, "re:") {
			subj = "Re: " + subj
		}
	}
	if to == "" && cc == "" {
		m.status = "need a recipient"
		return m, nil
	}
	req := mail.SendReq{ThreadID: th.ID, To: to, Cc: cc, Subject: subj, Body: body, ReplyAll: m.replyAll, AndDone: andDone}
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

func (m Model) openNewMessage() (tea.Model, tea.Cmd) {
	m.thread = mail.Thread{}
	m.openCompose(false, false)
	return m, nil
}

func (m Model) openReplyAll() (tea.Model, tea.Cmd) {
	if m.thread.ID == "" {
		if cur := m.current(); cur != nil {
			m.thread = *cur
		}
	}
	if m.thread.ID == "" {
		return m, nil
	}
	m.openCompose(true, false)
	return m, nil
}

func (m *Model) openCompose(replyAll, forward bool) {
	m.screen = screenCompose
	m.replyAll = replyAll
	m.forward = forward
	if forward {
		m.compose.SetValue("\n\n----------\n" + m.thread.Body)
	} else {
		m.compose.SetValue("")
	}
	if m.thread.ID == "" {
		m.composeTo, m.composeCc, m.composeSubj = "", "", ""
		m.composeFocus = focusTo
		m.compose.Placeholder = "Write a message…"
	} else {
		to, cc := mail.Recipients(m.thread, replyAll)
		if forward {
			to, cc = "", ""
		}
		m.composeTo, m.composeCc = to, cc
		m.composeSubj = replySubject(m.thread.Subject, forward)
		if forward {
			m.composeFocus = focusTo
		} else {
			m.composeFocus = focusBody
		}
		m.compose.Placeholder = "Write a reply…"
	}
	m.syncComposeFocus()
}

func replySubject(subj string, forward bool) string {
	if subj == "" {
		return ""
	}
	if forward && !hasPrefixFold(subj, "fwd:") {
		return "Fwd: " + subj
	}
	if !forward && !hasPrefixFold(subj, "re:") {
		return "Re: " + subj
	}
	return subj
}

func (m Model) act(a mail.Action) (tea.Model, tea.Cmd) {
	if ids := m.targetIDs(); len(ids) > 0 {
		m.lastID = ids[0]
		m.lastAct = a
	}
	if m.screen == screenThread && a == mail.ActDone {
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

func (m Model) handlePrompt(msg tea.KeyMsg, k string) (tea.Model, tea.Cmd) {
	if k == keys.Back {
		m.overlay = overlayNone
		return m, nil
	}
	if k == keys.Open {
		return m.applyPrompt()
	}
	if k == "backspace" && m.prompt != "" {
		m.prompt = m.prompt[:len(m.prompt)-1]
		return m, nil
	}
	if t := typedChars(msg, k); t != "" {
		m.prompt += t
	}
	return m, nil
}

func typedChars(msg tea.KeyMsg, k string) string {
	if len(msg.Runes) > 0 && msg.Type == tea.KeyRunes {
		return string(msg.Runes)
	}
	if len(k) == 1 {
		return k
	}
	return ""
}

func (m Model) applyPrompt() (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(m.prompt)
	m.overlay = overlayNone
	if name == "" {
		m.status = "need a " + m.promptTo
		return m, nil
	}
	act := mail.ActLabel.WithArg(name)
	if m.promptTo == "move" {
		act = mail.ActMove.WithArg(name)
	}
	return m.act(act)
}

func (m Model) openRemind() (tea.Model, tea.Cmd) {
	m.overlay = overlayRemind
	m.remindIdx = 0
	return m, nil
}

func (m Model) handleRemind(k string) (tea.Model, tea.Cmd) {
	opts := remindOptions(time.Now())
	switch k {
	case keys.Back:
		m.overlay = overlayNone
		return m, nil
	case keys.Next, "down":
		if m.remindIdx < len(opts)-1 {
			m.remindIdx++
		}
		return m, nil
	case keys.Prev, "up":
		if m.remindIdx > 0 {
			m.remindIdx--
		}
		return m, nil
	case keys.Open:
		m.overlay = overlayNone
		at := opts[m.remindIdx].At
		return m.act(mail.ActRemind.WithArg(at.Format(time.RFC3339)))
	}
	return m, nil
}

type remindChoice struct {
	Name string
	At   time.Time
}

func (c remindChoice) Line() string {
	return c.Name + "  " + c.At.Local().Format("Mon 15:04")
}

func remindOptions(now time.Time) []remindChoice {
	return []remindChoice{
		{Name: "later today", At: now.Add(3 * time.Hour)},
		{Name: "tomorrow", At: morningOf(now, 1, 9)},
		{Name: "next week", At: morningOf(now, 7, 9)},
	}
}

func morningOf(now time.Time, days, hour int) time.Time {
	t := now.AddDate(0, 0, days)
	return time.Date(t.Year(), t.Month(), t.Day(), hour, 0, 0, 0, t.Location())
}

func (m Model) removeLabels(all bool, move int) (tea.Model, tea.Cmd) {
	arg := ""
	if all {
		arg = "*"
	} else if cur := m.labelSource(); cur != nil {
		if n := len(cur.Labels); n > 0 {
			arg = cur.Labels[n-1]
		}
	}
	next, cmd := m.act(mail.ActRemoveLabel.WithArg(arg))
	mm, ok := next.(Model)
	if !ok {
		return next, cmd
	}
	if move > 0 && mm.cursor < len(mm.visible())-1 {
		mm.cursor++
	}
	if move < 0 && mm.cursor > 0 {
		mm.cursor--
	}
	return mm, cmd
}

func (m *Model) labelSource() *mail.Thread {
	if m.screen == screenThread && m.thread.ID != "" {
		return &m.thread
	}
	return m.current()
}
