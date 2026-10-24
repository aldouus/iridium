package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"iridium/internal/mail"
	"iridium/internal/theme"
)

func TestRowKeepsThreeColumns(t *testing.T) {
	st := theme.Monochrome().Styles()
	line := rowLine(st, mail.Thread{Sender: "Ada Lovelace", Subject: "Notes", Snippet: "please read"}, 80, false, false)
	if !strings.Contains(line, "Ada") || !strings.Contains(line, "Notes") || !strings.Contains(line, "please") {
		t.Fatalf("%q", line)
	}
	plain := stripANSI(line)
	ada := strings.Index(plain, "Ada")
	notes := strings.Index(plain, "Notes")
	please := strings.Index(plain, "please")
	if ada < 0 || notes <= ada || please <= notes {
		t.Fatalf("columns not spaced: %q", plain)
	}
	if notes-ada < 12 || please-notes < 8 {
		t.Fatalf("columns too tight: %q", plain)
	}
}

func TestRowFitsOneLine(t *testing.T) {
	st := theme.Monochrome().Styles()
	threads := []mail.Thread{
		{Sender: "Ada Lovelace", Subject: "Notes from Tuesday", Snippet: "Can you look at the attached draft before noon?", Unread: true},
		{Sender: "Grace Hopper", Subject: "Compiler flag", Snippet: "The new pass lands cleanly on the sample set.", Unread: true, Starred: true},
		{Sender: "Alan Kay", Subject: "The inbox as a medium", Snippet: "A list should feel like turning a page, not waiting."},
		{Sender: "山田太郎", Subject: "こんにちは", Snippet: "日本語の本文です"},
		{Sender: "Ada 👩‍💻", Subject: "family 👨‍👩‍👧", Snippet: "emoji cluster"},
		{Sender: "Ada", Subject: "\x1b[31mNotes\x1b[0m", Snippet: "plain"},
	}
	for _, width := range []int{20, 40, 60, 80, 100, 160} {
		for i, th := range threads {
			line := rowLine(st, th, width, i == 0, i == 0)
			if strings.Contains(line, "\n") {
				t.Fatalf("width %d row %d wrapped: %q", width, i, stripANSI(line))
			}
			if got := lipgloss.Width(line); got != width {
				t.Fatalf("width %d row %d display %d: %q", width, i, got, stripANSI(line))
			}
		}
	}
}

func TestRowMarks(t *testing.T) {
	st := theme.Monochrome().Styles()
	marked := mail.Thread{Sender: "Ada Lovelace", Subject: "Notes", Snippet: "please read", Unread: true, Starred: true}
	plain := stripANSI(rowLine(st, marked, 80, true, true))
	gutter := plain[:markCols]
	if !strings.Contains(gutter, ">") || !strings.Contains(gutter, "x") || !strings.Contains(gutter, "*") || !strings.Contains(gutter, "N") {
		t.Fatalf("marks: %q", plain)
	}
	empty := stripANSI(rowLine(st, mail.Thread{Sender: "Alan Kay", Subject: "S", Snippet: "x"}, 80, false, false))
	if strings.TrimSpace(empty[:markCols]) != "" {
		t.Fatalf("empty marks: %q", empty)
	}
	narrow := stripANSI(rowLine(st, marked, 1, true, true))
	if !strings.HasPrefix(narrow, ">") {
		t.Fatalf("width 1 should keep cursor mark: %q", narrow)
	}
	if strings.Contains(narrow, "\n") || lipgloss.Width(rowLine(st, marked, 1, true, true)) != 1 {
		t.Fatalf("width 1 wrapped: %q", narrow)
	}
	injected := stripANSI(rowLine(st, mail.Thread{Sender: "Ada", Subject: "\x1b[31mNotes\x1b[0m", Snippet: "x"}, 80, false, false))
	if strings.Contains(injected, "\x1b") || !strings.Contains(injected, "Notes") {
		t.Fatalf("csi: %q", injected)
	}
}

func stripANSI(s string) string {
	var b strings.Builder
	skip := false
	for _, r := range s {
		if r == 0x1b {
			skip = true
			continue
		}
		if skip {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				skip = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func TestTruncateSnippet(t *testing.T) {
	if got := mail.Truncate("one two three four", 8); got != "one two…" && !strings.HasSuffix(got, "…") {
		t.Fatalf("%q", got)
	}
}
