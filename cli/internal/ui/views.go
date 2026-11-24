package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"iridium/internal/gfx"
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
	hint := "j/k  enter reply-all  e done  esc"
	if len(m.thread.Attachments) > 0 {
		hint = "j/k  tab files  enter save  e done  esc"
	}
	foot := m.styles.Help.Render(hint)
	if m.status != "" {
		foot = m.styles.Help.Render(m.status)
	}
	return m.showPage(m.threadDocument()) + "\n" + foot
}

func (m Model) threadDocument() string {
	textW := frameTextWidth(m.width)
	parts := []string{m.mailHeader(textW)}
	if body := m.mailBody(textW); body != "" {
		parts = append(parts, "", body)
	}
	if files := m.fileBlock(textW); files != "" {
		parts = append(parts, "", files)
	}
	frame := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(m.theme.Border).
		Render(lipgloss.JoinVertical(lipgloss.Left, parts...))
	return m.dimPage(frame)
}

func (m Model) letterFrame(inner string) string {
	return m.sheet(inner, true)
}

func (m Model) sheet(inner string, stretch bool) string {
	page := letterPage(m.width, m.height)
	st := lipgloss.NewStyle().
		Border(lipgloss.NormalBorder()).
		BorderForeground(m.theme.Border).
		Padding(page.marginY, page.marginX).
		Width(page.width)
	if stretch {
		st = st.Height(page.height)
	}
	return st.Render(inner)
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
	page := letterPage(m.width, m.height)
	textW := page.textWidth()
	var b strings.Builder
	b.WriteString(m.styles.Title.Render(title))
	writeBlock := func(s string) {
		if s == "" {
			return
		}
		b.WriteByte('\n')
		b.WriteString(s)
	}
	writeBlock(m.fromLine())
	writeBlock(m.fromMenu())
	writeBlock(m.headerLine("To    ", m.composeTo, m.composeFocus == fieldTo))
	if m.composeFocus == fieldTo {
		writeBlock(m.suggestView())
	}
	writeBlock(m.headerLine("Cc    ", m.composeCc, m.composeFocus == fieldCc))
	if m.composeFocus == fieldCc {
		writeBlock(m.suggestView())
	}
	writeBlock(m.headerLine("Bcc   ", m.composeBcc, m.composeFocus == fieldBcc))
	if m.composeFocus == fieldBcc {
		writeBlock(m.suggestView())
	}
	writeBlock(m.headerLine("Subj  ", m.composeSubj, m.composeFocus == fieldSubject))
	files := m.renderFiles(m.attachments, textW, 4)
	fileRows := 0
	if files != "" {
		fileRows = strings.Count(files, "\n") + 1
	}
	used := strings.Count(b.String(), "\n") + 1
	contentH := page.height - 2*page.marginY
	bodyH := contentH - used - fileRows
	if bodyH < 3 {
		bodyH = 3
	}
	ta := m.compose
	ta.SetWidth(textW)
	ta.SetHeight(bodyH)
	writeBlock(ta.View())
	if files != "" {
		writeBlock(files)
	}
	foot := m.styles.Help.Render("tab fields  from ← →  tab completes  ctrl+enter send  esc")
	if m.status != "" {
		foot = m.styles.Help.Render(m.status)
	}
	return placeTop(m.letterFrame(b.String()), m.width, max(1, m.height-1)) + "\n" + foot
}

func (m Model) fromLine() string {
	value := m.composeFrom
	if value == "" {
		value = "no address"
	}
	line := "From  " + value
	if m.composeFocus == fieldFrom {
		line += "  ← →"
		return m.styles.Accent.Render(line)
	}
	return m.styles.Muted.Render(line)
}

func (m Model) fromMenu() string {
	if m.composeFocus != fieldFrom {
		return ""
	}
	choices := m.fromChoices()
	if len(choices) < 2 {
		return ""
	}
	cur := mail.EmailOf(m.composeFrom)
	var b strings.Builder
	for i, a := range choices {
		if i > 0 {
			b.WriteByte('\n')
		}
		line := "      " + a.Format()
		if strings.EqualFold(a.Email, cur) {
			b.WriteString(m.styles.Accent.Render(line))
		} else {
			b.WriteString(m.styles.Dim.Render(line))
		}
	}
	return b.String()
}

func (m Model) suggestView() string {
	if len(m.composeSuggest) == 0 {
		return ""
	}
	var b strings.Builder
	for i, a := range m.composeSuggest {
		if i > 0 {
			b.WriteByte('\n')
		}
		line := "      " + a.String()
		if i == m.suggestIdx {
			b.WriteString(m.styles.Accent.Render(line))
		} else {
			b.WriteString(m.styles.Dim.Render(line))
		}
	}
	return b.String()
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

func (m Model) lightPage() bool {
	if strings.Contains(strings.ToLower(m.theme.Name), "light") {
		return true
	}
	return !lipgloss.HasDarkBackground()
}

func (m Model) bodyStyle() lipgloss.Style {
	if m.lightPage() {
		return lipgloss.NewStyle().Foreground(lipgloss.Color("#1a1a1a"))
	}
	return m.styles.Text
}

func (m Model) headerInk() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color("#1a1a1a")).
		Background(lipgloss.Color("#f4f4f4"))
}

func (m Model) mailHeader(textW int) string {
	st := m.headerInk()
	var lines []string
	if s := strings.TrimSpace(m.thread.Subject); s != "" {
		lines = append(lines, st.Bold(true).Width(textW).Render(clipCells(s, textW)))
	}
	add := func(label, value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		lines = append(lines, st.Width(textW).Render(clipCells(label+value, textW)))
	}
	add("From  ", m.thread.Sender)
	to := m.thread.To
	if to == "" {
		to = m.thread.LastTo
	}
	add("To    ", to)
	cc := m.thread.Cc
	if cc == "" {
		cc = m.thread.LastCc
	}
	add("Cc    ", cc)
	if len(lines) == 0 {
		return st.Width(textW).Render("")
	}
	return strings.Join(lines, "\n")
}

func (m Model) mailBody(textW int) string {
	raw := threadBody(m.thread)
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	st := m.bodyStyle()
	lines := strings.Split(mail.LinkWrap(raw, textW), "\n")
	for i, ln := range lines {
		if lipgloss.Width(ln) > textW {
			ln = ansi.Truncate(ln, textW, "")
		}
		lines[i] = st.Render(ln)
	}
	return strings.Join(lines, "\n")
}

func (m Model) fileBlock(textW int) string {
	if len(m.thread.Attachments) == 0 {
		return ""
	}
	var blocks []string
	for i, a := range m.thread.Attachments {
		if strings.HasPrefix(a.Mime, "image/") && len(a.Data) > 0 {
			if s, ok := gfx.Block(a.Data, textW, 8, gfx.Available()); ok {
				if fitted := fitLines(s, textW); fitted != "" {
					blocks = append(blocks, fitted)
				}
			}
		}
		name := a.Filename
		if name == "" {
			name = "attachment"
		}
		st := m.styles.Muted
		if i == m.fileIdx {
			st = m.headerInk()
		}
		var lines []string
		for _, ln := range strings.Split(mail.OSCWrap(name, name, textW), "\n") {
			if lipgloss.Width(ln) > textW {
				ln = ansi.Truncate(ln, textW, "")
			}
			lines = append(lines, st.Width(textW).Render(ln))
		}
		blocks = append(blocks, strings.Join(lines, "\n"))
	}
	return lipgloss.JoinVertical(lipgloss.Left, blocks...)
}

func (m Model) dimPage(frame string) string {
	w := max(1, m.width)
	// A line as wide as the terminal makes the cursor wrap before the newline.
	if w > 1 {
		w--
	}
	h := lipgloss.Height(frame)
	if view := m.height - 1; view > h {
		h = view
	}
	if h < 1 {
		h = 1
	}
	page := lipgloss.Place(w, h, lipgloss.Center, lipgloss.Top, frame,
		lipgloss.WithWhitespaceBackground(m.dimBg()),
	)
	return clampPage(page, w)
}

func (m Model) showPage(doc string) string {
	lines := strings.Split(doc, "\n")
	h := max(1, m.height-1)
	top := m.vp.YOffset
	if top < 0 {
		top = 0
	}
	if top > len(lines) {
		top = len(lines)
	}
	width := max(1, m.width)
	var b strings.Builder
	shown := 0
	for i := top; i < len(lines) && shown < h; i++ {
		if shown > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(clampCells(lines[i], width))
		shown++
	}
	for shown < h {
		if shown > 0 {
			b.WriteByte('\n')
		}
		shown++
	}
	return b.String()
}

func clampPage(s string, w int) string {
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = clampCells(ln, w)
	}
	return strings.Join(lines, "\n")
}

func clampCells(s string, w int) string {
	if w < 1 || ansi.StringWidth(s) <= w {
		return s
	}
	return ansi.Truncate(s, w, "")
}

func (m Model) dimBg() lipgloss.Color {
	if m.lightPage() {
		return "#d4d4d4"
	}
	return "#202020"
}

func clipCells(s string, w int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if w < 1 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	if w == 1 {
		return ansi.Truncate(s, 1, "")
	}
	return ansi.Truncate(s, w, "…")
}

func fitLines(s string, w int) string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		n := lipgloss.Width(ln)
		if n > w*2 {
			continue
		}
		if n > w {
			ln = ansi.Truncate(ln, w, "")
		}
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}
