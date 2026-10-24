package ui

import (
	"strings"
	"time"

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
		return overlayBox(m.viewHelp(), body, m.width, m.height)
	case overlayUnsub:
		return overlayBox(m.viewUnsub(), body, m.width, m.height)
	case overlayCommand:
		return overlayBox(m.viewCommand(), body, m.width, m.height)
	case overlaySearch:
		return body + "\n" + m.styles.Accent.Render("/"+m.searchQ)
	case overlayPrompt:
		return body + "\n" + m.styles.Accent.Render(m.promptTo+": "+m.prompt)
	case overlayRemind:
		return overlayBox(m.viewRemind(), body, m.width, m.height)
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
	head := m.styles.Title.Render(m.thread.Subject) + "\n" + m.styles.Muted.Render(m.thread.Sender)
	m.vp.Height = max(3, m.height-3)
	foot := m.styles.Help.Render("j/k  enter reply-all  e done  esc")
	if m.status != "" {
		foot = m.styles.Help.Render(m.status)
	}
	return head + "\n" + m.vp.View() + "\n" + foot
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
	headers := m.headerLine("To", m.composeTo, m.composeFocus == focusTo) + "\n" +
		m.headerLine("Cc", m.composeCc, m.composeFocus == focusCc) + "\n" +
		m.headerLine("Subject", m.composeSubj, m.composeFocus == focusSubject)
	foot := "ctrl+enter / alt+enter / ctrl+s send  tab fields  esc"
	if m.status != "" {
		foot = m.status
	}
	return m.styles.Title.Render(title) + "\n" + headers + "\n" + m.compose.View() + "\n" + m.styles.Help.Render(foot)
}

func (m Model) headerLine(name, value string, focus bool) string {
	line := name + "  " + value
	if focus {
		return m.styles.Accent.Render(line + "█")
	}
	return m.styles.Muted.Render(line)
}

func (m Model) viewHelp() string {
	lines := strings.Split(strings.TrimRight(keys.Cheatsheet, "\n"), "\n")
	inner := max(6, m.height-12)
	if inner > len(lines) {
		inner = len(lines)
	}
	off := m.helpOff
	if off < 0 {
		off = 0
	}
	if off > len(lines)-inner {
		off = max(0, len(lines)-inner)
	}
	shown := strings.Join(lines[off:off+inner], "\n")
	return m.styles.Title.Render("shortcuts") + "\n" + m.styles.Text.Render(shown) + "\n" + m.styles.Help.Render("j/k scroll")
}

func (m Model) viewUnsub() string {
	host := m.unsub.Host()
	if host == "" {
		host = "(unknown host)"
	}
	return m.styles.Title.Render("unsubscribe") + "\n" +
		m.styles.Accent.Render(host) + "\n" +
		m.styles.Help.Render("enter confirm  esc cancel")
}

func (m Model) viewRemind() string {
	var b strings.Builder
	b.WriteString(m.styles.Title.Render("remind"))
	b.WriteByte('\n')
	for i, opt := range remindOptions(time.Now()) {
		line := opt.Line()
		if i == m.remindIdx {
			b.WriteString(m.styles.RowActive.Render("> " + line))
		} else {
			b.WriteString(m.styles.Row.Render("  " + line))
		}
		b.WriteByte('\n')
	}
	return b.String()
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
