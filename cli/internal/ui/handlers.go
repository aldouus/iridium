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
			return m.exitSearch()
		}
		if k == keys.Open {
			m.overlay = overlayNone
			return m.submitSearch()
		}
		if k == "backspace" {
			m.dropSearchRune()
			return m, nil
		}
		if k == " " || msg.Type == tea.KeySpace {
			m.searchQ += " "
			return m, nil
		}
		if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 {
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

func (m *Model) dropSearchRune() {
	r := []rune(m.searchQ)
	if len(r) == 0 {
		return
	}
	m.searchQ = string(r[:len(r)-1])
}

func (m *Model) bumpList() {
	m.listGen++
	m.loadingMore = false
}

func (m Model) goSplit(split mail.Split) (tea.Model, tea.Cmd) {
	m.split = split
	m.cursor = 0
	m.screen = screenList
	m.overlay = overlayNone
	m.searching = false
	m.searchApplied = ""
	m.nextToken = ""
	m.bumpList()
	return m, m.loadList
}

func (m Model) submitSearch() (tea.Model, tea.Cmd) {
	q := strings.TrimSpace(m.searchQ)
	if q == "" {
		return m.exitSearch()
	}
	if !m.searching {
		m.savedList = append([]mail.Thread(nil), m.list...)
		m.savedToken = m.nextToken
		m.savedCursor = m.cursor
	}
	m.searching = true
	m.searchApplied = q
	m.cursor = 0
	m.loadingMore = false
	m.screen = screenList
	m.bumpList()
	return m, m.loadList
}

func (m Model) exitSearch() (tea.Model, tea.Cmd) {
	m.bumpList()
	if !m.searching {
		return m, nil
	}
	m.searching = false
	m.searchApplied = ""
	m.list = m.savedList
	m.nextToken = m.savedToken
	m.cursor = m.savedCursor
	m.loadingMore = false
	return m, nil
}

func (m Model) pageMore() (Model, tea.Cmd) {
	if m.nextToken == "" || m.loadingMore || m.store == nil {
		return m, nil
	}
	m.bumpList()
	m.loadingMore = true
	return m, m.loadMore
}

func (m Model) handleList(k string) (tea.Model, tea.Cmd) {
	switch k {
	case keys.Next, "down":
		if m.cursor < len(m.visible())-1 {
			m.cursor++
		} else {
			return m.pageMore()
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
		m.filter = ""
		if m.searching {
			return m.exitSearch()
		}
	}
	return m, nil
}

func (m Model) handleThread(k string) (tea.Model, tea.Cmd) {
	switch k {
	case keys.Back:
		m.screen = screenList
		return m, nil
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
	m.screen = screenCompose
	m.replyAll = replyAll
	m.forward = forward
	if forward {
		m.compose.SetValue("\n\n----------\n" + m.thread.Body)
	} else {
		m.compose.SetValue("")
	}
	m.compose.Focus()
}

func (m Model) act(a mail.Action) (tea.Model, tea.Cmd) {
	if ids := m.targetIDs(); len(ids) > 0 {
		m.lastID = ids[0]
		m.lastAct = a
		if cur := m.current(); cur != nil && cur.ID == m.lastID {
			m.lastThread = *cur
		} else if m.screen == screenThread && m.thread.ID == m.lastID {
			m.lastThread = m.thread
		}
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
