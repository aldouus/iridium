package ui

import (
	"context"
	"strings"
	"time"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"

	"iridium/internal/clipimg"
	"iridium/internal/gfx"
	"iridium/internal/keys"
	"iridium/internal/mail"
)

func (m Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := keys.Normalize(msg.String())
	if k == keys.Quit {
		return m, tea.Quit
	}
	if n, ok := accountKey(k); ok && m.screen != screenSignIn && m.screen != screenCompose {
		return m.switchAccount(n)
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
			remote := m.searchRemote
			m.overlay = overlayNone
			m.searchQ = ""
			m.searchRemote = false
			if remote {
				return m, m.loadList
			}
			return m, nil
		}
		if k == keys.Open {
			q := strings.TrimSpace(m.searchQ)
			m.overlay = overlayNone
			if q == "" {
				return m, nil
			}
			return m, m.searchCmd(q)
		}
		if k == "backspace" {
			if m.searchQ != "" {
				m.searchQ = m.searchQ[:len(m.searchQ)-1]
			}
			return m, nil
		}
		if len(msg.Runes) == 1 && msg.Type == tea.KeyRunes {
			m.searchRemote = false
			m.searchQ += string(msg.Runes)
		}
		return m, nil
	case overlayPrompt:
		if k == keys.Back {
			m.overlay = overlayNone
			return m, nil
		}
		if k == keys.Open {
			text := strings.TrimSpace(m.prompt)
			to := m.promptTo
			m.overlay = overlayNone
			m.prompt = ""
			return m.submitPrompt(to, text)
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
		keys.GoCalendar:  mail.Calendar,
		keys.GoChat:      mail.Chat,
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
			if strings.HasPrefix(cur.ID, "cal:") || strings.HasPrefix(cur.ID, "chat:") {
				m.thread = *cur
				m.fileIdx = -1
				m = m.layoutThreadViewport()
				m.vp.GotoTop()
				m.screen = screenThread
				return m, nil
			}
			return m, m.loadThread(cur.ID)
		}
	case keys.Go:
		m.gChord = true
	case keys.Done:
		return m.act(mail.ActDone)
	case keys.NotDone:
		return m.act(mail.ActUndone)
	case keys.Star:
		return m.act(m.starAct())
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
		return m.unsubscribe()
	case keys.Undo:
		return m, m.undoCmd()
	case keys.Search:
		m.overlay = overlaySearch
	case keys.Compose:
		return m, m.openCompose(composeNew)
	case keys.Label:
		return m.openPrompt("label")
	case keys.RemoveLabel:
		return m.removeLabel(0)
	case keys.RemoveNext:
		return m.removeLabel(1)
	case keys.RemovePrev:
		return m.removeLabel(-1)
	case keys.RemoveAll:
		return m.labelIDs(m.targetIDs(), "", "clear")
	case keys.Move:
		return m.openPrompt("move")
	case keys.FilterUnread:
		return m.toggleFilter("unread")
	case keys.FilterStarred:
		return m.toggleFilter("starred")
	case keys.FilterImp:
		return m.toggleFilter("important")
	case keys.FilterNoReply:
		return m.toggleFilter("noreply")
	case keys.Back:
		remote := m.searchRemote
		m.selected = map[string]bool{}
		m.searchQ = ""
		m.searchRemote = false
		m.filter = ""
		if remote {
			return m, m.loadList
		}
	}
	return m, nil
}

func (m Model) handleThread(k string) (tea.Model, tea.Cmd) {
	switch k {
	case keys.Back:
		m.screen = screenList
		return m, m.loadList
	case keys.Open:
		if m.fileIdx >= 0 && m.fileIdx < len(m.thread.Attachments) {
			return m, m.saveFile()
		}
		return m, m.openCompose(composeReplyAll)
	case keys.NextSplit:
		if len(m.thread.Attachments) > 0 {
			m.cycleFile(1)
			y := m.vp.YOffset
			m = m.layoutThreadViewport()
			m.vp.YOffset = y
		}
		return m, nil
	case keys.Reply:
		return m, m.openCompose(composeReply)
	case keys.Forward:
		return m, m.openCompose(composeForward)
	case keys.Done:
		return m.act(mail.ActDone)
	case keys.NotDone:
		return m.act(mail.ActUndone)
	case keys.Star:
		return m.act(m.starAct())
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
		return m, m.openCompose(composeNew)
	case keys.Search:
		m.overlay = overlaySearch
		return m, nil
	case keys.Label:
		return m.openPrompt("label")
	case keys.Move:
		return m.openPrompt("move")
	case keys.RemoveLabel:
		return m.removeLabel(0)
	case keys.RemoveAll:
		return m.labelIDs(m.targetIDs(), "", "clear")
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
	if msg.Paste {
		m.acceptPaste(string(msg.Runes))
		return m, nil
	}
	if k == keys.Back {
		if m.recipientFocus() && len(m.composeSuggest) > 0 {
			m.composeSuggest = nil
			return m, nil
		}
		m.leaveCompose()
		return m, nil
	}
	if k == keys.Send || k == keys.SendDone {
		return m.submit(k == keys.SendDone, false)
	}
	if k == keys.SaveDraft {
		return m.submit(false, true)
	}
	if k == keys.Schedule {
		return m.openPrompt("schedule")
	}
	if k == keys.Snippet {
		return m.openPrompt("snippet")
	}
	if k == keys.CycleFrom {
		m.cycleFrom()
		return m, nil
	}
	if k == keys.PasteImage {
		return m, m.readClip()
	}
	if k == keys.DropAttach {
		if n := len(m.attachments); n > 0 {
			m.attachments = m.attachments[:n-1]
			m.status = "attachment dropped"
		}
		return m, nil
	}
	if k == keys.NextSplit {
		if m.acceptSuggest() {
			return m, nil
		}
		m.cycleFocus(1)
		return m, nil
	}
	if k == keys.PrevSplit {
		m.cycleFocus(-1)
		return m, nil
	}
	if m.composeFocus == fieldFrom {
		switch k {
		case "left", "up":
			m.cycleFromDir(-1)
		case "right", "down", keys.Open:
			m.cycleFromDir(1)
		}
		return m, nil
	}
	if m.recipientFocus() && len(m.composeSuggest) > 0 {
		switch k {
		case "up":
			m.moveSuggest(-1)
			return m, nil
		case "down":
			m.moveSuggest(1)
			return m, nil
		case keys.Open:
			m.acceptSuggest()
			return m, nil
		}
	}
	if m.composeFocus != fieldBody {
		m.editHeader(msg, k)
		return m, nil
	}
	var cmd tea.Cmd
	m.compose, cmd = m.compose.Update(msg)
	return m, cmd
}

func (m *Model) leaveCompose() {
	m.compose.Blur()
	if m.prev == screenThread && m.thread.ID != "" {
		m.screen = screenThread
		return
	}
	if m.thread.ID != "" && m.composeKind != composeNew {
		m.screen = screenThread
		return
	}
	m.screen = screenList
}

func (m *Model) acceptPaste(text string) {
	if atts := mail.AttachmentsFromPaste(text); len(atts) > 0 {
		m.attachments = append(m.attachments, atts...)
		m.status = "attached"
		return
	}
	m.insertText(text)
}

func (m *Model) insertText(text string) {
	switch m.composeFocus {
	case fieldFrom:
		return
	case fieldTo:
		m.composeTo += text
		m.headerEdited = true
	case fieldCc:
		m.composeCc += text
		m.headerEdited = true
	case fieldBcc:
		m.composeBcc += text
		m.headerEdited = true
	case fieldSubject:
		m.composeSubj += text
		m.headerEdited = true
	default:
		m.compose.InsertString(text)
	}
	m.refreshSuggest()
}

func (m *Model) editHeader(msg tea.KeyMsg, k string) {
	field := m.headerField()
	if field == nil {
		return
	}
	if k == "backspace" && *field != "" {
		r := []rune(*field)
		*field = string(r[:len(r)-1])
		m.headerEdited = true
		m.refreshSuggest()
		return
	}
	if msg.Type == tea.KeyRunes && len(msg.Runes) > 0 {
		*field += string(msg.Runes)
		m.headerEdited = true
		m.refreshSuggest()
	}
}

func (m *Model) headerField() *string {
	switch m.composeFocus {
	case fieldTo:
		return &m.composeTo
	case fieldCc:
		return &m.composeCc
	case fieldBcc:
		return &m.composeBcc
	case fieldSubject:
		return &m.composeSubj
	default:
		return nil
	}
}

func (m *Model) cycleFocus(delta int) {
	n := 6
	v := (int(m.composeFocus) + delta) % n
	if v < 0 {
		v += n
	}
	m.composeFocus = composeField(v)
	m.composeSuggest = nil
	m.suggestIdx = 0
	if m.composeFocus == fieldBody {
		m.compose.Focus()
	} else {
		m.compose.Blur()
	}
}

func (m *Model) cycleFrom() {
	m.cycleFromDir(1)
}

func (m *Model) cycleFromDir(delta int) {
	choices := m.fromChoices()
	if len(choices) == 0 {
		return
	}
	cur := mail.EmailOf(m.composeFrom)
	idx := 0
	for i, a := range choices {
		if strings.EqualFold(a.Email, cur) {
			idx = i
			break
		}
	}
	idx = (idx + delta) % len(choices)
	if idx < 0 {
		idx += len(choices)
	}
	m.composeFrom = choices[idx].Format()
	m.headerEdited = true
}

func (m Model) fromChoices() []mail.Alias {
	if len(m.aliases) > 0 {
		return m.aliases
	}
	if m.selfEmail != "" {
		return []mail.Alias{{Email: m.selfEmail, Primary: true}}
	}
	return nil
}

func (m Model) recipientFocus() bool {
	return m.composeFocus == fieldTo || m.composeFocus == fieldCc || m.composeFocus == fieldBcc
}

func (m Model) contacts() []mail.Addr {
	threads := append([]mail.Thread(nil), m.list...)
	if m.thread.ID != "" {
		threads = append(threads, m.thread)
	}
	return mail.Contacts(threads, m.selfAddrs())
}

func (m *Model) refreshSuggest() {
	m.composeSuggest = nil
	m.suggestIdx = 0
	if !m.recipientFocus() {
		return
	}
	field := m.headerField()
	if field == nil {
		return
	}
	token := currentToken(*field)
	if token == "" {
		return
	}
	m.composeSuggest = mail.MatchContacts(m.contacts(), token, 5)
}

func currentToken(s string) string {
	if i := strings.LastIndex(s, ","); i >= 0 {
		return strings.TrimSpace(s[i+1:])
	}
	return strings.TrimSpace(s)
}

func (m *Model) acceptSuggest() bool {
	if len(m.composeSuggest) == 0 {
		return false
	}
	if m.suggestIdx < 0 || m.suggestIdx >= len(m.composeSuggest) {
		m.suggestIdx = 0
	}
	field := m.headerField()
	if field == nil {
		return false
	}
	addr := m.composeSuggest[m.suggestIdx]
	base := ""
	if i := strings.LastIndex(*field, ","); i >= 0 {
		base = strings.TrimSpace((*field)[:i]) + ", "
	}
	*field = base + addr.String() + ", "
	m.headerEdited = true
	m.composeSuggest = nil
	m.suggestIdx = 0
	return true
}

func (m *Model) moveSuggest(delta int) {
	n := len(m.composeSuggest)
	if n == 0 {
		return
	}
	m.suggestIdx = (m.suggestIdx + delta) % n
	if m.suggestIdx < 0 {
		m.suggestIdx += n
	}
}

func (m Model) readClip() tea.Cmd {
	return func() tea.Msg {
		if data, mime, ok := clipimg.Read(); ok {
			return clipMsg{data: data, mime: mime, image: true}
		}
		text, err := clipboard.ReadAll()
		if err != nil || text == "" {
			return clipMsg{}
		}
		return clipMsg{text: text}
	}
}

func (m *Model) attach(data []byte, mimeType, name string) {
	if len(data) == 0 {
		return
	}
	if name == "" {
		name = mailName(mimeType)
	}
	m.attachments = append(m.attachments, mail.Attachment{
		Filename: name,
		Mime:     mimeType,
		Data:     data,
		Inline:   strings.HasPrefix(mimeType, "image/"),
	})
}

func mailName(mimeType string) string {
	switch {
	case strings.Contains(mimeType, "jpeg"):
		return "pasted.jpg"
	case strings.Contains(mimeType, "gif"):
		return "pasted.gif"
	case strings.Contains(mimeType, "webp"):
		return "pasted.webp"
	default:
		return "pasted.png"
	}
}

func (m Model) submit(andDone, draft bool) (tea.Model, tea.Cmd) {
	req := m.outgoing(andDone, draft)
	if strings.TrimSpace(req.To) == "" && !draft {
		m.status = "need a recipient"
		return m, nil
	}
	m.compose.Blur()
	m.leaveCompose()
	return m, func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := m.store.Send(ctx, req); err != nil {
			return statusMsg(err.Error())
		}
		if draft {
			return statusMsg("draft saved")
		}
		return statusMsg("sent")
	}
}

func (m Model) outgoing(andDone, draft bool) mail.SendReq {
	to, cc, subj := m.composeTo, m.composeCc, m.composeSubj
	useThread := m.thread.ID != "" && !m.forward && !m.headerEdited && (m.composeKind != composeNew || m.replyAll)
	if to == "" && cc == "" && useThread {
		to, cc = mail.Reply(m.selfAddrs(), m.thread, m.replyAll || m.composeKind == composeReplyAll)
	}
	if subj == "" && useThread {
		subj = mail.Subject(m.thread.Subject, false)
	}
	if subj == "" && m.forward && !m.headerEdited {
		subj = mail.Subject(m.thread.Subject, true)
	}
	reply := m.composeKind == composeReply || m.composeKind == composeReplyAll || (m.replyAll && m.thread.ID != "")
	req := mail.SendReq{
		From:        m.composeFrom,
		To:          to,
		Cc:          cc,
		Bcc:         m.composeBcc,
		Subject:     subj,
		Body:        m.compose.Value(),
		ReplyAll:    m.replyAll || m.composeKind == composeReplyAll,
		AndDone:     andDone && reply && !draft,
		Forward:     m.forward || m.composeKind == composeForward,
		Draft:       draft,
		Attachments: m.attachments,
	}
	if reply && m.thread.ID != "" {
		req.ThreadID = m.thread.ID
		if !req.Forward {
			req.InReplyTo = m.thread.MessageID
			req.References = m.thread.References
		}
	}
	return req
}

func (m Model) selfAddrs() []string {
	var out []string
	if m.selfEmail != "" {
		out = append(out, m.selfEmail)
	}
	for _, a := range m.aliases {
		if a.Email != "" {
			out = append(out, a.Email)
		}
	}
	return out
}

func (m Model) defaultFrom() string {
	for _, a := range m.aliases {
		if a.Default || a.Primary {
			return a.Format()
		}
	}
	if m.selfEmail != "" {
		return m.selfEmail
	}
	return ""
}

func (m Model) loadAccount() tea.Cmd {
	return func() tea.Msg {
		a, ok := m.store.(mail.Accounter)
		if !ok || m.store == nil {
			return accountMsg{}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		email, aliases, err := a.Account(ctx)
		return accountMsg{email: email, aliases: aliases, err: err}
	}
}

func (m *Model) openCompose(kind composeKind) tea.Cmd {
	if m.screen != screenCompose {
		m.prev = m.screen
	}
	m.composeKind = kind
	m.replyAll = kind == composeReplyAll
	m.forward = kind == composeForward
	m.headerEdited = false
	m.attachments = nil
	m.screen = screenCompose
	switch kind {
	case composeNew:
		m.composeTo, m.composeCc, m.composeBcc, m.composeSubj = "", "", "", ""
		m.composeFocus = fieldTo
		m.compose.SetValue("")
	case composeForward:
		m.composeTo, m.composeCc, m.composeBcc = "", "", ""
		m.composeSubj = mail.Subject(m.thread.Subject, true)
		m.composeFocus = fieldTo
		m.compose.SetValue(forwardQuote(m.thread))
		for _, a := range m.thread.Attachments {
			if len(a.Data) > 0 {
				m.attachments = append(m.attachments, a)
			}
		}
	default:
		m.composeTo, m.composeCc = mail.Reply(m.selfAddrs(), m.thread, kind == composeReplyAll)
		m.composeBcc = ""
		m.composeSubj = mail.Subject(m.thread.Subject, false)
		m.composeFocus = fieldBody
		m.compose.SetValue("")
	}
	m.composeSuggest = nil
	m.suggestIdx = 0
	if m.composeFrom == "" {
		m.composeFrom = m.defaultFrom()
	}
	*m = m.layoutCompose()
	if m.composeFocus == fieldBody {
		m.compose.Focus()
	} else {
		m.compose.Blur()
	}
	if len(m.aliases) == 0 {
		return m.loadAccount()
	}
	return nil
}

func (m *Model) cycleFile(delta int) {
	n := len(m.thread.Attachments)
	if n == 0 {
		return
	}
	if m.fileIdx < 0 {
		if delta < 0 {
			m.fileIdx = n - 1
		} else {
			m.fileIdx = 0
		}
		return
	}
	m.fileIdx = (m.fileIdx + delta) % n
	if m.fileIdx < 0 {
		m.fileIdx += n
	}
}

func (m Model) saveFile() tea.Cmd {
	if m.fileIdx < 0 || m.fileIdx >= len(m.thread.Attachments) {
		return nil
	}
	idx := m.fileIdx
	a := m.thread.Attachments[idx]
	id := m.thread.ID
	dir := m.saveDir
	return func() tea.Msg {
		if len(a.Data) == 0 && m.store != nil && id != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if th, err := m.store.Get(ctx, id); err == nil && idx < len(th.Attachments) {
				a = th.Attachments[idx]
			}
		}
		path, err := mail.SaveAttachment(a, dir)
		if err != nil {
			return statusMsg(err.Error())
		}
		return statusMsg("saved " + path)
	}
}

func forwardQuote(t mail.Thread) string {
	var b strings.Builder
	b.WriteString("\n\n----------\n")
	if t.Sender != "" {
		b.WriteString("From: " + t.Sender + "\n")
	}
	if t.To != "" {
		b.WriteString("To: " + t.To + "\n")
	}
	if t.Subject != "" {
		b.WriteString("Subject: " + t.Subject + "\n")
	}
	b.WriteString("\n")
	b.WriteString(t.Body)
	return b.String()
}

func (m Model) renderFiles(files []mail.Attachment, maxCols, maxRows int) string {
	if maxCols < 8 {
		maxCols = 8
	}
	if maxRows < 1 {
		maxRows = 1
	}
	var b strings.Builder
	images := 0
	for _, a := range files {
		name := a.Filename
		if name == "" {
			name = "attachment"
		}
		if strings.HasPrefix(a.Mime, "image/") && len(a.Data) > 0 && images < 3 {
			if s, ok := gfx.Block(a.Data, maxCols, maxRows, gfx.Available()); ok {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(s)
				images++
				continue
			}
		}
		if a.Filename == "" && len(a.Data) == 0 {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(m.styles.Dim.Render("[" + name + "]"))
	}
	return b.String()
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

func accountKey(k string) (int, bool) {
	for _, prefix := range []string{"ctrl+", "alt+"} {
		if strings.HasPrefix(k, prefix) && len(k) == len(prefix)+1 {
			d := k[len(prefix)]
			if d >= '1' && d <= '9' {
				return int(d - '1'), true
			}
		}
	}
	return 0, false
}
