package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"iridium/internal/keys"
	"iridium/internal/mail"
)

func (m Model) View() string {
	var body string
	switch m.screen {
	case screenSignIn:
		body = m.viewSignIn()
	case screenThread:
		body = m.viewThread()
	case screenCompose:
		body = m.viewCompose()
	default:
		body = m.viewList()
	}
	switch m.overlay {
	case overlayHelp:
		return overlayBox(m.styles.Title.Render("shortcuts")+"\n"+m.styles.Text.Render(keys.Cheatsheet), body, m.width, m.height)
	case overlayCommand:
		return overlayBox(m.viewCommand(), body, m.width, m.height)
	case overlaySearch:
		return body + "\n" + m.styles.Accent.Render("/"+m.searchQ)
	case overlayPrompt:
		return body + "\n" + m.styles.Accent.Render(m.promptTo+": "+m.prompt)
	}
	return body
}

func (m Model) viewSignIn() string {
	sentence := m.styles.Text.Render("Sign in to read your mail.")
	label := "Sign in with Google"
	if m.authing {
		label = "Opening browser…"
	}
	btn := m.styles.Button.Render(label)
	if m.err != "" {
		btn = m.styles.Muted.Render(m.err)
	}
	block := sentence + "\n\n" + btn
	return center(block, m.width, m.height)
}

func (m Model) viewList() string {
	imp := m.styles.Tab
	oth := m.styles.Tab
	if m.split == mail.Important {
		imp = m.styles.TabActive
	} else if m.split == mail.Other {
		oth = m.styles.TabActive
	}
	tabs := imp.Render("Important") + oth.Render("Other")
	if m.split != mail.Important && m.split != mail.Other {
		tabs += m.styles.TabActive.Render(string(m.split))
	}
	header := lipgloss.NewStyle().Width(max(1, m.width)).Render(tabs)
	bodyH := max(1, m.height-2)
	vis := m.visible()
	off := m.cursor - bodyH + 1
	if off < 0 {
		off = 0
	}
	if m.cursor < off {
		off = m.cursor
	}
	var b strings.Builder
	b.WriteString(header + "\n")
	if len(vis) == 0 {
		b.WriteString(m.styles.Dim.Render("  no messages"))
	}
	for i := off; i < len(vis) && i < off+bodyH; i++ {
		b.WriteString(rowLine(m.styles, vis[i], m.width, i == m.cursor))
		b.WriteByte('\n')
	}
	if m.err != "" {
		b.WriteString(m.styles.Muted.Render(m.err))
	} else if m.status != "" {
		b.WriteString(m.styles.Help.Render(m.status))
	} else if m.filter != "" {
		b.WriteString(m.styles.Help.Render("filter " + m.filter))
	}
	return b.String()
}

func (m Model) viewThread() string {
	files := m.renderFiles(m.thread.Attachments, max(8, m.width-4), 8)
	fileRows := 0
	if files != "" {
		fileRows = strings.Count(files, "\n") + 1
	}
	head := m.styles.Title.Render(m.thread.Subject) + "\n" + m.styles.Muted.Render(m.thread.Sender)
	m.vp.Height = max(3, m.height-3-fileRows)
	foot := m.styles.Help.Render("j/k  enter reply-all  e done  esc")
	if m.status != "" {
		foot = m.styles.Help.Render(m.status)
	}
	body := head + "\n" + m.vp.View()
	if files != "" {
		body += "\n" + files
	}
	return body + "\n" + foot
}

func (m Model) viewCompose() string {
	title := "New message"
	switch m.composeKind {
	case composeForward:
		title = "Forward"
	case composeReplyAll:
		title = "Reply all"
	case composeReply:
		title = "Reply"
	}
	meta := m.headerLine("From  ", m.composeFrom, m.composeFocus == fieldFrom)
	meta += "\n" + m.headerLine("To    ", m.composeTo, m.composeFocus == fieldTo)
	meta += "\n" + m.headerLine("Cc    ", m.composeCc, m.composeFocus == fieldCc)
	meta += "\n" + m.headerLine("Subj  ", m.composeSubj, m.composeFocus == fieldSubject)
	files := m.renderFiles(m.attachments, max(8, m.width-4), 6)
	foot := m.styles.Help.Render("tab fields  ctrl+enter send  ctrl+s draft  ctrl+v image  esc")
	if m.status != "" {
		foot = m.styles.Help.Render(m.status)
	}
	out := m.styles.Title.Render(title) + "\n" + meta + "\n" + m.compose.View()
	if files != "" {
		out += "\n" + files
	}
	return out + "\n" + foot
}

func (m Model) headerLine(label, value string, focused bool) string {
	line := label + value
	if focused {
		line += "▏"
		return m.styles.Accent.Render(line)
	}
	return m.styles.Muted.Render(line)
}

func overlayBox(inner, under string, width, height int) string {
	box := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		Padding(1, 2).
		Width(min(72, max(24, width-8))).
		MaxHeight(max(6, height-4)).
		Render(inner)
	return center(box, width, height)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
