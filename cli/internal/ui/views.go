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
	var out string
	switch m.overlay {
	case overlayHelp:
		out = overlayBox(m.styles.Title.Render("shortcuts")+"\n"+m.styles.Text.Render(keys.Cheatsheet), body, m.width, m.height, m.theme.Accessible())
	case overlayCommand:
		out = overlayBox(m.viewCommand(), body, m.width, m.height, m.theme.Accessible())
	case overlaySearch:
		out = body + "\n" + m.styles.Accent.Render("/"+m.searchQ)
	case overlayPrompt:
		out = body + "\n" + m.styles.Accent.Render(m.promptTo+": "+m.prompt)
	default:
		out = body
	}
	return m.paintPage(out)
}

func (m Model) paintPage(s string) string {
	if m.theme.Accessible() || m.theme.Name != "high-contrast" {
		return s
	}
	w, h := max(1, m.width), max(1, m.height)
	return lipgloss.NewStyle().
		Background(m.theme.PageBg).
		Width(w).
		Height(h).
		MaxHeight(h).
		Render(s)
}

func (m Model) viewSignIn() string {
	sentence := m.styles.Text.Render("Sign in to read your mail.")
	label := "Sign in with Google"
	if m.authing {
		label = "Opening browser…"
	}
	btn := m.styles.Button.Render(label)
	if m.err != "" {
		btn = m.styles.Error.Render(m.err)
	}
	block := sentence + "\n\n" + btn
	return center(block, m.width, m.height)
}

func (m Model) viewList() string {
	imp, oth, extra := m.tabStrip()
	tabs := imp + oth + extra
	w := max(1, m.width)
	header := lipgloss.NewStyle().MaxHeight(1).MaxWidth(w).Width(w).Render(tabs)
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
		b.WriteString(rowLine(m.styles, vis[i], m.width, i == m.cursor, m.selected[vis[i].ID]))
		b.WriteByte('\n')
	}
	if m.err != "" {
		b.WriteString(m.styles.Error.Render(m.err))
	} else if m.status != "" {
		b.WriteString(m.styles.Help.Render(m.status))
	} else if m.filter != "" {
		b.WriteString(m.styles.Help.Render("filter " + m.filter))
	}
	return b.String()
}

func (m Model) viewThread() string {
	row := listRow{width: max(1, m.width)}
	w := max(1, m.width)
	head := m.styles.Title.MaxHeight(1).MaxWidth(w).Width(w).Render(row.threadSubject(m.thread)) +
		"\n" + m.styles.Muted.MaxHeight(1).MaxWidth(w).Width(w).Render(row.threadSender(m.thread))
	m.vp.Height = max(3, m.height-3)
	foot := m.styles.Help.Render("j/k  enter reply-all  e done  esc")
	if m.err != "" {
		foot = m.styles.Error.Render(m.err)
	} else if m.status != "" {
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
	to, cc := mail.Recipients(m.thread, m.replyAll)
	meta := m.styles.Muted.Render("To  " + to)
	if cc != "" {
		meta += "\n" + m.styles.Muted.Render("Cc  "+cc)
	}
	foot := m.styles.Help.Render("ctrl+enter send  esc")
	if m.err != "" {
		foot = m.styles.Error.Render(m.err)
	} else if m.status != "" {
		foot = m.styles.Help.Render(m.status)
	}
	return m.styles.Title.Render(title) + "\n" + meta + "\n" + m.compose.View() + "\n" + foot
}

func (m Model) tabStrip() (imp, oth, extra string) {
	idle, active := m.styles.Tab, m.styles.TabActive
	sample := idle.Render("Important") + idle.Render("Other")
	if m.split != mail.Important && m.split != mail.Other {
		sample += active.Render(string(m.split))
	}
	if lipgloss.Width(sample) > max(1, m.width) {
		idle = idle.UnsetPadding().UnsetBorderStyle().UnsetBorderBottom()
		active = active.UnsetPadding().UnsetBorderStyle().UnsetBorderBottom()
	}
	imp, oth = idle.Render("Important"), idle.Render("Other")
	if m.split == mail.Important {
		imp = active.Render("Important")
	} else if m.split == mail.Other {
		oth = active.Render("Other")
	}
	if m.split != mail.Important && m.split != mail.Other {
		extra = active.Render(string(m.split))
	}
	return imp, oth, extra
}

func overlayBox(inner, under string, width, height int, plain bool) string {
	box := lipgloss.NewStyle().
		Padding(1, 2).
		Width(min(72, max(24, width-8))).
		MaxHeight(max(6, height-4))
	if !plain {
		box = box.Border(lipgloss.NormalBorder())
	}
	return center(box.Render(inner), width, height)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
