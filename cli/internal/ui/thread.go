package ui

import (
	"strings"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

type threadView struct {
	msgs      []mail.Message
	focus     int
	open      []bool
	quoteOpen []bool
	starts    []int
	styles    theme.Styles
}

func newThreadView(t mail.Thread, styles theme.Styles) threadView {
	msgs := append([]mail.Message(nil), t.Messages...)
	if len(msgs) == 0 {
		n := mail.Message{From: t.Sender, To: t.To, Body: t.Body}.Normalized()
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

func (v *threadView) next() {
	if v.focus < len(v.msgs)-1 {
		v.focus++
	}
}

func (v *threadView) prev() {
	if v.focus > 0 {
		v.focus--
	}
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

func (v threadView) attachment() (mail.Attachment, bool) {
	if v.focus < 0 || v.focus >= len(v.msgs) {
		return mail.Attachment{}, false
	}
	atts := v.msgs[v.focus].Attachments
	if len(atts) == 0 {
		return mail.Attachment{}, false
	}
	return atts[0], true
}

func (v *threadView) Render() string {
	var b strings.Builder
	v.starts = v.starts[:0]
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
		if !v.open[i] {
			continue
		}
		if body := indentBlock(msg.Body); body != "" {
			b.WriteString(v.styles.Text.Render(body))
			b.WriteByte('\n')
			line += strings.Count(body, "\n") + 1
		}
		if msg.Quote != "" {
			if v.quoteOpen[i] {
				q := indentBlock(msg.Quote)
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
			name := att.Filename
			if name == "" {
				name = "attachment"
			}
			b.WriteString(v.styles.Muted.Render("  attachment  " + name))
			b.WriteByte('\n')
			line++
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func (v threadView) header(i int, msg mail.Message) string {
	mark := "▸"
	if i < len(v.open) && v.open[i] {
		mark = "▼"
	}
	cur := "  "
	if i == v.focus {
		cur = "> "
	}
	who := msg.From
	if who == "" {
		who = "unknown"
	}
	line := cur + mark + " " + who
	if msg.Date != "" {
		line += "  ·  " + msg.Date
	}
	return line
}

func (v threadView) focusLine() int {
	if v.focus >= 0 && v.focus < len(v.starts) {
		return v.starts[v.focus]
	}
	return 0
}

func indentBlock(s string) string {
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = "  " + ln
	}
	return strings.Join(lines, "\n")
}
