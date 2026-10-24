package ui

import (
	"strconv"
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
	s := mail.Sanitizer{}
	v := m.tview
	v.SetSize(m.width, max(3, m.height-3))
	ctx := s.String(m.thread.Sender)
	if n := len(v.msgs); n > 0 {
		ctx += "  ·  " + strconv.Itoa(n)
		if n == 1 {
			ctx += " message"
		} else {
			ctx += " messages"
		}
	}
	head := v.headerLines(s.String(m.thread.Subject), ctx)
	ink := termInk{}
	foot := ink.faint("j/k  cards    ctrl+d/u  scroll    enter  reply-all    e  done    esc")
	if m.status != "" {
		foot = ink.faint(s.String(m.status))
	}
	return head + "\n" + v.View() + "\n" + foot
}

func (m Model) viewCompose() string {
	title := "New message"
	if m.forward {
		title = "Forward"
	} else if m.thread.ID != "" && m.replyAll {
		title = "Reply all"
	} else if m.thread.ID != "" {
		title = "Reply"
	}
	to, cc := m.replyAddresses()
	meta := m.styles.Muted.Render("To  " + to)
	if cc != "" {
		meta += "\n" + m.styles.Muted.Render("Cc  "+cc)
	}
	return m.styles.Title.Render(title) + "\n" + meta + "\n" + m.compose.View() + "\n" + m.styles.Help.Render("ctrl+enter send  esc")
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
