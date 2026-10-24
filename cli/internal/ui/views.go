package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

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
	case overlayCommand:
		return overlayBox(m.viewCommand(), body, m.width, m.height)
	case overlaySearch:
		return body + "\n" + m.styles.Accent.Render("/"+m.searchQ)
	case overlayPrompt:
		return body + "\n" + m.styles.Accent.Render(m.promptTo+": "+m.prompt)
	}
	return body
}

func (m Model) viewHelp() string {
	lines := helpLines()
	page := m.helpPageSize()
	off := m.helpOff
	if off < 0 {
		off = 0
	}
	maxOff := max(0, len(lines)-page)
	if off > maxOff {
		off = maxOff
	}
	end := min(len(lines), off+page)
	shown := strings.Join(lines[off:end], "\n")
	inner := m.styles.Title.Render("shortcuts") + "\n" + m.styles.Text.Render(shown)
	if maxOff > 0 {
		inner += "\n" + m.styles.Help.Render(fmt.Sprintf("j/k scroll  %d–%d/%d", off+1, end, len(lines)))
	}
	return inner
}

func (m Model) statusLine() string {
	if m.err != "" {
		return m.styles.Title.Render("Error") + "  " + m.styles.Muted.Render(m.err)
	}
	if m.busy != "" {
		frame := spinFrames[m.spin%len(spinFrames)]
		return m.styles.Help.Render(frame + " " + m.busy)
	}
	if m.status != "" {
		return m.styles.Help.Render(m.status)
	}
	if m.filter != "" {
		return m.styles.Help.Render("filter " + m.filter)
	}
	return ""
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
	off, bodyH := m.listWindow()
	vis := m.visible()
	var b strings.Builder
	b.WriteString(header + "\n")
	if len(vis) == 0 && m.busy == "" && m.err == "" {
		b.WriteString(m.styles.Dim.Render("  no messages"))
	}
	for i := off; i < len(vis) && i < off+bodyH; i++ {
		b.WriteString(rowLine(m.styles, vis[i], m.width, i == m.cursor))
		b.WriteByte('\n')
	}
	if line := m.statusLine(); line != "" {
		b.WriteString(line)
	}
	return b.String()
}

func (m Model) viewThread() string {
	head := m.styles.Title.Render(m.thread.Subject) + "\n" + m.styles.Muted.Render(m.thread.Sender)
	m.vp.Height = max(3, m.height-3)
	foot := m.styles.Help.Render("j/k  enter reply-all  e done  esc")
	if line := m.statusLine(); line != "" {
		foot = line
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
	to, cc := mail.Recipients(m.thread, m.replyAll)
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
