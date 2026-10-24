package ui

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

func rowLine(th theme.Styles, t mail.Thread, width int, active bool) string {
	if width < 20 {
		width = 20
	}
	senderW := max(12, width*22/100)
	subjW := max(16, width*38/100)
	snipW := max(10, width-senderW-subjW-4)
	sender := pad(mail.Truncate(displaySender(t.Sender), senderW), senderW)
	subj := pad(mail.Truncate(t.Subject, subjW), subjW)
	snipSrc := t.Snippet
	if tag := t.Tag(); tag != "" {
		snipSrc = tag + "  " + t.Snippet
	}
	snip := pad(mail.Truncate(snipSrc, snipW), snipW)
	line := sender + "  " + subj + "  " + snip
	st := th.Row
	if active {
		st = th.RowActive
	}
	if t.Unread && !active {
		st = th.Unread
	}
	return st.Width(width).Render(line)
}

func displaySender(from string) string {
	from = strings.TrimSpace(from)
	if i := strings.Index(from, "<"); i > 0 {
		return strings.Trim(from[:i], `"' `)
	}
	return from
}

func pad(s string, w int) string {
	n := utf8.RuneCountInString(s)
	if n >= w {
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
