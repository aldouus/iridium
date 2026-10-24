package ui

import (
	"context"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/keys"
	"iridium/internal/mail"
)

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := keys.Normalize(msg.String())
	if m.overlay != overlayNone {
		return m.handleOverlay(msg, k)
	}
	if k == keys.Help && m.screen != screenCompose {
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
	m.list = nil
	m.screen = screenList
	m.overlay = overlayNone
	return m.withBusy("Loading list…", m.loadList)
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
			m.threadReq = cur.ID
			return m.withBusy("Opening thread…", m.loadThread(cur.ID))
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
		m.thread = mail.Thread{}
		m.openCompose(false, false)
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
	switch k {
	case keys.Back:
		m.screen = screenList
		return m.withBusy("Loading list…", m.loadList)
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
		m.openCompose(false, false)
		return m, nil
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
		m.discardDraft()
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
	to, cc := mail.Recipients(th, m.replyAll)
	if m.forward {
		to = ""
	}
	subj := th.Subject
	if m.forward && subj != "" && !hasPrefixFold(subj, "fwd:") {
		subj = "Fwd: " + subj
	} else if subj != "" && !hasPrefixFold(subj, "re:") {
		subj = "Re: " + subj
	}
	req := mail.SendReq{ThreadID: th.ID, To: to, Cc: cc, Subject: subj, Body: body, ReplyAll: m.replyAll, AndDone: andDone}
	_, clear := m.drafts.matching(th.ID, m.replyAll, m.forward)
	drafts := m.drafts
	store := m.store
	m.compose.Blur()
	if m.thread.ID != "" {
		m.screen = screenThread
	} else {
		m.screen = screenList
	}
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := store.Send(ctx, req); err != nil {
			return statusMsg(err.Error())
		}
		if clear {
			if err := drafts.remove(); err != nil {
				return failMsg{err: err}
			}
		}
		return statusMsg("sent")
	}
}

func hasPrefixFold(s, p string) bool {
	return strings.HasPrefix(strings.ToLower(s), strings.ToLower(p))
}

func (m *Model) openCompose(replyAll, forward bool) {
	m.screen = screenCompose
	m.replyAll = replyAll
	m.forward = forward
	body := ""
	if forward {
		body = "\n\n----------\n" + m.thread.Body
	}
	if d, ok := m.drafts.matching(m.thread.ID, replyAll, forward); ok {
		body = d.Body
	} else if _, err := m.drafts.read(); err != nil && !os.IsNotExist(err) {
		m.err = draftErrText(err)
	}
	m.compose.SetValue(body)
	m.compose.Focus()
}

func (m Model) act(a mail.Action) (tea.Model, tea.Cmd) {
	ids := m.targetIDs()
	if len(ids) == 0 {
		return m, nil
	}
	m.lastID = ids[0]
	m.lastAct = a
	if m.screen == screenThread && a == mail.ActDone {
		m.screen = screenList
	}
	return m.withBusy("Working…", m.modify(a))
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
