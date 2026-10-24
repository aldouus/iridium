package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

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
	if utf8.RuneCountInString(marks) > w {
		return pad("", w)
	}
	return marks + r.columns(t, w-utf8.RuneCountInString(marks))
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
	senderW, subjW, snipW := splitCols(rest - gaps)
	return pad(displaySender(t.Sender), senderW) +
		strings.Repeat(" ", colGap) +
		pad(t.Subject, subjW) +
		strings.Repeat(" ", colGap) +
		pad(t.Snippet, snipW)
}

func splitCols(avail int) (sender, subject, snippet int) {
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

func threadMarks(t mail.Thread) string {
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

func displaySender(from string) string {
	from = strings.TrimSpace(from)
	if i := strings.Index(from, "<"); i > 0 {
		return strings.Trim(from[:i], `"' `)
	}
	return from
}

func pad(s string, w int) string {
	if w <= 0 {
		return ""
	}
	s = mail.Truncate(s, w)
	n := utf8.RuneCountInString(s)
	if n > w {
		return string([]rune(s)[:w])
	}
	if n == w {
		return s
	}
	return s + strings.Repeat(" ", w-n)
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
