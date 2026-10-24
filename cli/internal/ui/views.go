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
		return overlayBox(m.viewHelp(), m.width, m.height)
	case overlayCommand:
		return overlayBox(m.viewCommand(), m.width, m.height)
	case overlaySearch:
		return body + "\n" + m.styles.Accent.Render("/"+m.searchQ)
	case overlayPrompt:
		return body + "\n" + m.styles.Accent.Render(m.promptTo+": "+m.prompt)
	}
	return body
}

func (m Model) helpBox() (textW, textH int, st lipgloss.Style) {
	width, height := m.width, m.height
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	st = lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Padding(1, 2)
	fw, fh := st.GetFrameSize()
	if width <= fw || height <= fh {
		st = lipgloss.NewStyle().Border(lipgloss.NormalBorder())
		fw, fh = st.GetFrameSize()
	}
	textW = max(1, width-fw)
	textH = max(1, height-fh)
	hp := st.GetHorizontalPadding()
	vp := st.GetVerticalPadding()
	boxW := textW + hp
	if boxW > 72 {
		boxW = 72
		textW = max(1, boxW-hp)
	}
	boxH := textH + vp
	st = st.Width(boxW).Height(boxH)
	return textW, textH, st
}

func (m Model) helpLayout() (page int, showFoot bool, textW int, st lipgloss.Style) {
	var textH int
	textW, textH, st = m.helpBox()
	n := len(helpLines())
	switch {
	case textH <= 1:
		return 0, false, textW, st
	case n+1 <= textH:
		return n, false, textW, st
	case textH == 2:
		return 1, false, textW, st
	default:
		return textH - 2, true, textW, st
	}
}

func (m Model) viewHelp() string {
	lines := helpLines()
	page, showFoot, textW, _ := m.helpLayout()
	off := m.helpOff
	if off < 0 {
		off = 0
	}
	maxOff := 0
	if page > 0 {
		maxOff = max(0, len(lines)-page)
	}
	if off > maxOff {
		off = maxOff
	}
	end := off
	if page > 0 {
		end = off + page
		if end > len(lines) {
			end = len(lines)
		}
	}
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(clipCols("shortcuts", textW)))
	for _, ln := range lines[off:end] {
		b.WriteByte('\n')
		b.WriteString(m.styles.Text.Render(clipCols(ln, textW)))
	}
	if showFoot && maxOff > 0 {
		foot := fmt.Sprintf("j/k %d–%d/%d", off+1, end, len(lines))
		if lipgloss.Width(foot) > textW {
			foot = fmt.Sprintf("%d–%d/%d", off+1, end, len(lines))
		}
		b.WriteByte('\n')
		b.WriteString(m.styles.Help.Render(clipCols(foot, textW)))
	}
	return b.String()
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
	off, bodyH := m.listWindow()
	vis := m.visible()
	var b strings.Builder
	b.WriteString(m.listHeader() + "\n")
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

func (m Model) listHeader() string {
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
	return lipgloss.NewStyle().Width(max(1, m.width)).Render(tabs)
}

func (m Model) headerHeight() int {
	h := m.listHeader()
	if h == "" {
		return 1
	}
	n := strings.Count(h, "\n") + 1
	if n < 1 {
		return 1
	}
	return n
}

func overlayBox(inner string, width, height int) string {
	_, _, st := (Model{width: width, height: height}).helpBox()
	return center(st.Render(inner), width, height)
}
