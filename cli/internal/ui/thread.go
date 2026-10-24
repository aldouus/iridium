package ui

import (
	"strings"
	"unicode/utf8"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

type threadView struct {
	msgs       []mail.Message
	focus      int
	open       []bool
	quoteOpen  []bool
	starts     []int
	bodyStarts []int
	styles     theme.Styles
}

func newThreadView(t mail.Thread, styles theme.Styles) threadView {
	msgs := append([]mail.Message(nil), t.Messages...)
	if len(msgs) == 0 {
		n := mail.Message{From: t.Sender, To: t.To, Body: stripRepeatedHeader(t)}.Normalized()
		msgs = []mail.Message{n}
	}
	n := len(msgs)
	open := make([]bool, n)
	if n > 0 {
		open[n-1] = true
	}
	return threadView{
		msgs:      msgs,
		focus:     max(0, n-1),
		open:      open,
		quoteOpen: make([]bool, n),
		styles:    styles,
	}
}

func stripRepeatedHeader(t mail.Thread) string {
	lines := strings.Split(t.Body, "\n")
	i := 0
	if i < len(lines) && lines[i] == t.Sender {
		i++
	}
	if i < len(lines) && lines[i] == t.Subject {
		i++
	}
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return strings.Join(lines[i:], "\n")
}

func (v *threadView) next() bool {
	if v.focus < len(v.msgs)-1 {
		v.focus++
		return true
	}
	return false
}

func (v *threadView) prev() bool {
	if v.focus > 0 {
		v.focus--
		return true
	}
	return false
}

func (v *threadView) toggle() {
	i := v.focus
	if i < 0 || i >= len(v.msgs) {
		return
	}
	if !v.open[i] {
		v.open[i] = true
		return
	}
	if v.msgs[i].Quote != "" && !v.quoteOpen[i] {
		v.quoteOpen[i] = true
		return
	}
	v.open[i] = false
	v.quoteOpen[i] = false
}

func (v *threadView) toggleAll() {
	allOpen := true
	for _, o := range v.open {
		if !o {
			allOpen = false
			break
		}
	}
	for i := range v.open {
		if allOpen {
			v.open[i] = i == len(v.open)-1
			v.quoteOpen[i] = false
		} else {
			v.open[i] = true
		}
	}
}

func (v threadView) focusedOpen() bool {
	return v.focus >= 0 && v.focus < len(v.open) && v.open[v.focus]
}

func (v threadView) attachment() (mail.Attachment, bool) {
	if v.focus < 0 || v.focus >= len(v.msgs) {
		return mail.Attachment{}, false
	}
	for _, a := range v.msgs[v.focus].Attachments {
		if len(a.Data) > 0 || a.AttachmentID != "" {
			return a, true
		}
	}
	return mail.Attachment{}, false
}

func (v *threadView) Render(width int) string {
	s := mail.Sanitizer{}
	inner := width - 2
	if inner < 8 {
		inner = 8
	}
	var b strings.Builder
	v.starts = v.starts[:0]
	v.bodyStarts = v.bodyStarts[:0]
	line := 0
	for i, msg := range v.msgs {
		if i > 0 {
			b.WriteByte('\n')
			line++
		}
		v.starts = append(v.starts, line)
		head := v.header(i, msg)
		if i == v.focus {
			b.WriteString(v.styles.Accent.Render(head))
		} else {
			b.WriteString(v.styles.Muted.Render(head))
		}
		b.WriteByte('\n')
		line++
		bodyLine := line
		if !v.open[i] {
			v.bodyStarts = append(v.bodyStarts, -1)
			continue
		}
		if body := indentWrap(s.String(msg.Body), inner); body != "" {
			b.WriteString(v.styles.Text.Render(body))
			b.WriteByte('\n')
			line += strings.Count(body, "\n") + 1
		}
		if msg.Quote != "" {
			if v.quoteOpen[i] {
				q := indentWrap(s.String(msg.Quote), inner)
				b.WriteString(v.styles.Dim.Render(q))
				b.WriteByte('\n')
				line += strings.Count(q, "\n") + 1
			} else {
				b.WriteString(v.styles.Dim.Render("  ▸ quoted reply"))
				b.WriteByte('\n')
				line++
			}
		}
		for _, att := range msg.Attachments {
			name := s.Filename(att.Filename)
			b.WriteString(v.styles.Muted.Render("  attachment  " + name))
			b.WriteByte('\n')
			line++
		}
		v.bodyStarts = append(v.bodyStarts, bodyLine)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (v threadView) header(i int, msg mail.Message) string {
	s := mail.Sanitizer{}
	mark := "▸"
	if i < len(v.open) && v.open[i] {
		mark = "▼"
	}
	cur := "  "
	if i == v.focus {
		cur = "> "
	}
	who := s.String(msg.From)
	if who == "" {
		who = "unknown"
	}
	line := cur + mark + " " + who
	if msg.Date != "" {
		line += "  ·  " + s.String(msg.Date)
	}
	return line
}

func (v threadView) focusLine() int {
	if v.focus >= 0 && v.focus < len(v.starts) {
		return v.starts[v.focus]
	}
	return 0
}

func (v threadView) focusBodyLine() int {
	if v.focus >= 0 && v.focus < len(v.bodyStarts) && v.bodyStarts[v.focus] >= 0 {
		return v.bodyStarts[v.focus]
	}
	return v.focusLine()
}

func indentWrap(s string, width int) string {
	if s == "" {
		return ""
	}
	wrapped := wrapText(s, width)
	lines := strings.Split(wrapped, "\n")
	for i, ln := range lines {
		lines[i] = "  " + ln
	}
	return strings.Join(lines, "\n")
}

func wrapText(s string, width int) string {
	if width < 1 {
		width = 1
	}
	var out []string
	for _, line := range strings.Split(s, "\n") {
		out = append(out, wrapLine(line, width)...)
	}
	return strings.Join(out, "\n")
}

func wrapLine(s string, width int) []string {
	if s == "" {
		return []string{""}
	}
	if utf8.RuneCountInString(s) <= width {
		return []string{s}
	}
	var out []string
	for _, word := range strings.Fields(s) {
		if len(out) == 0 {
			out = append(out, breakWord(word, width)...)
			continue
		}
		last := out[len(out)-1]
		if utf8.RuneCountInString(last)+1+utf8.RuneCountInString(word) <= width {
			out[len(out)-1] = last + " " + word
			continue
		}
		out = append(out, breakWord(word, width)...)
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func breakWord(s string, width int) []string {
	if width < 1 {
		width = 1
	}
	runes := []rune(s)
	if len(runes) <= width {
		return []string{s}
	}
	var out []string
	for len(runes) > 0 {
		n := width
		if n > len(runes) {
			n = len(runes)
		}
		out = append(out, string(runes[:n]))
		runes = runes[n:]
	}
	return out
}
