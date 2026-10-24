package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

const (
	markCols = 5
	colGap   = 2
)

// listRow paints one inbox line: a fixed gutter of cursor/select/star/unread
// marks, then sender / subject / snippet sized to exactly `width` cells.
type listRow struct {
	width    int
	active   bool
	selected bool
}

func rowLine(th theme.Styles, t mail.Thread, width int, active, selected bool) string {
	return listRow{width: width, active: active, selected: selected}.render(th, t)
}

func (r listRow) render(th theme.Styles, t mail.Thread) string {
	w := r.width
	if w < 1 {
		w = 1
	}
	line := r.fit(t, w)
	st := th.Row
	if r.active {
		st = th.RowActive
	} else if t.Unread {
		st = th.Unread
	}
	return st.MaxHeight(1).MaxWidth(w).Width(w).Render(line)
}

func (r listRow) fit(t mail.Thread, w int) string {
	marks := r.marks(t)
	mw := ansi.StringWidth(marks)
	if mw > w {
		return ansi.Truncate(marks, w, "")
	}
	return marks + r.columns(t, w-mw)
}

func (r listRow) marks(t mail.Thread) string {
	buf := [markCols]byte{' ', ' ', ' ', ' ', ' '}
	if r.active {
		buf[0] = '>'
	}
	if r.selected {
		buf[1] = 'x'
	}
	if t.Starred {
		buf[2] = '*'
	}
	if t.Unread {
		buf[3] = 'N'
	}
	return string(buf[:])
}

func (r listRow) columns(t mail.Thread, rest int) string {
	if rest <= 0 {
		return ""
	}
	gaps := 2 * colGap
	if rest < 3+gaps {
		return pad(displaySender(t.Sender), rest)
	}
	senderW, subjW, snipW := r.splitCols(rest - gaps)
	return pad(displaySender(t.Sender), senderW) +
		strings.Repeat(" ", colGap) +
		pad(t.Subject, subjW) +
		strings.Repeat(" ", colGap) +
		pad(t.Snippet, snipW)
}

func (listRow) splitCols(avail int) (sender, subject, snippet int) {
	if avail <= 0 {
		return 0, 0, 0
	}
	sender = max(1, avail*22/100)
	subject = max(1, avail*38/100)
	snippet = avail - sender - subject
	if snippet < 1 {
		need := 1 - snippet
		snippet = 1
		for need > 0 && subject > 1 {
			subject--
			need--
		}
		for need > 0 && sender > 1 {
			sender--
			need--
		}
		snippet = avail - sender - subject
	}
	return sender, subject, snippet
}

func (listRow) threadPrefix(t mail.Thread) string {
	var b strings.Builder
	if t.Unread {
		b.WriteByte('N')
	}
	if t.Starred {
		b.WriteByte('*')
	}
	if b.Len() == 0 {
		return ""
	}
	b.WriteByte(' ')
	return b.String()
}

func (r listRow) threadSubject(t mail.Thread) string {
	w := r.width
	if w < 1 {
		w = 1
	}
	return pad(r.threadPrefix(t)+t.Subject, w)
}

func (r listRow) threadSender(t mail.Thread) string {
	w := r.width
	if w < 1 {
		w = 1
	}
	return pad(t.Sender, w)
}

func displaySender(from string) string {
	from = cleanCells(from)
	if i := strings.Index(from, "<"); i > 0 {
		return strings.Trim(from[:i], `"' `)
	}
	return from
}

// cleanCells flattens whitespace and drops CSI / C0/C1 so a subject cannot
// inject color or break --plain resets. Local to row/header rendering.
func cleanCells(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	var b strings.Builder
	skip := 0 // 1 = ESC, 2 = CSI
	for _, r := range s {
		switch skip {
		case 1:
			if r == '[' {
				skip = 2
				continue
			}
			skip = 0
			continue
		case 2:
			if r >= 0x40 && r <= 0x7E {
				skip = 0
			}
			continue
		}
		if r == 0x1b {
			skip = 1
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		if !unicode.IsPrint(r) && !unicode.IsSpace(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = cleanCells(s)
	if ansi.StringWidth(s) > w {
		s = ansi.Truncate(s, w, "…")
	}
	n := ansi.StringWidth(s)
	if n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func center(s string, width, height int) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, s)
}
