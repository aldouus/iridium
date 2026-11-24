package mail

import (
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// Snippet is a saved reply stored on the backend.
type Snippet struct {
	ID   string
	Name string
	Body string
}

// AwaitingReply reports that the latest message was sent by one of self.
func AwaitingReply(t Thread, self []string) bool {
	if t.Draft || strings.HasPrefix(t.ID, "cal:") || strings.HasPrefix(t.ID, "chat:") {
		return false
	}
	from := t.LastFrom
	if from == "" {
		from = t.Sender
	}
	from = strings.ToLower(from)
	if from == "" {
		return false
	}
	for _, s := range self {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && strings.Contains(from, s) {
			return true
		}
	}
	return false
}

// ParseWhen accepts 30m, 2h, 1d, tomorrow, or empty (next morning).
func ParseWhen(s string, now time.Time) (time.Time, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" || s == "tomorrow" {
		return NextMorning(now), nil
	}
	if strings.HasSuffix(s, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(s, "d"))
		if err != nil || n <= 0 {
			return time.Time{}, errWhen
		}
		return now.Add(time.Duration(n) * 24 * time.Hour), nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return time.Time{}, errWhen
	}
	return now.Add(d), nil
}

var errWhen = errString("use 30m, 2h, 1d, or tomorrow")

type errString string

func (e errString) Error() string { return string(e) }

var linkRE = regexp.MustCompile(`https?://[^\s<>"']+`)

// HTTPLinks returns unique http(s) URLs in s, in order.
func HTTPLinks(s string) []string {
	found := linkRE.FindAllString(s, -1)
	seen := map[string]bool{}
	var out []string
	for _, u := range found {
		u = strings.TrimRight(u, ".,);]")
		if u == "" || seen[u] {
			continue
		}
		seen[u] = true
		out = append(out, u)
	}
	return out
}

// LinkWrap wraps s to width. Every visual piece of a URL is an OSC 8 link to
// the full URL, so a wrap does not leave only the first line selectable.
func LinkWrap(s string, width int) string {
	if width < 1 {
		width = 1
	}
	s = soften(s)
	var b strings.Builder
	col := 0
	nl := func() {
		b.WriteByte('\n')
		col = 0
	}
	writeRunes := func(text string) {
		for _, r := range text {
			if r == '\n' {
				nl()
				continue
			}
			w := cells(r)
			if w == 0 {
				continue
			}
			if col > 0 && col+w > width {
				nl()
			}
			b.WriteRune(r)
			col += w
		}
	}
	writeLink := func(full string) {
		full = strings.ReplaceAll(full, "\x1b", "")
		left := full
		for len(left) > 0 {
			if col >= width {
				nl()
			}
			chunk := takeCells(left, width-col)
			if chunk == "" {
				nl()
				continue
			}
			b.WriteString("\x1b]8;;" + full + "\x1b\\")
			b.WriteString(chunk)
			b.WriteString("\x1b]8;;\x1b\\")
			col += ansi.StringWidth(chunk)
			left = left[len(chunk):]
		}
	}
	rest := s
	for {
		loc := linkRE.FindStringIndex(rest)
		if loc == nil {
			writeRunes(rest)
			return b.String()
		}
		writeRunes(rest[:loc[0]])
		raw := rest[loc[0]:loc[1]]
		url := strings.TrimRight(raw, ".,);]")
		writeLink(url)
		writeRunes(raw[len(url):])
		rest = rest[loc[1]:]
	}
}

// OSCWrap wraps text to width and tags every visual line with target, so a
// wrapped attachment name or URL stays one selectable link.
func OSCWrap(target, text string, width int) string {
	if width < 1 {
		width = 1
	}
	target = strings.ReplaceAll(target, "\x1b", "")
	text = soften(text)
	var b strings.Builder
	col := 0
	open := func() {
		if target != "" {
			b.WriteString("\x1b]8;;" + target + "\x1b\\")
		}
	}
	close := func() {
		if target != "" {
			b.WriteString("\x1b]8;;\x1b\\")
		}
	}
	for _, r := range text {
		if r == '\n' {
			if col > 0 {
				close()
			}
			b.WriteByte('\n')
			col = 0
			continue
		}
		w := cells(r)
		if w == 0 {
			continue
		}
		if col > 0 && col+w > width {
			close()
			b.WriteByte('\n')
			col = 0
		}
		if col == 0 {
			open()
		}
		b.WriteRune(r)
		col += w
	}
	if col > 0 {
		close()
	}
	return b.String()
}

func soften(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	return s
}

func cells(r rune) int {
	if r == '\n' || r < 0x20 || r == 0x7f {
		return 0
	}
	n := ansi.StringWidth(string(r))
	if n < 1 {
		return 1
	}
	return n
}

func takeCells(s string, n int) string {
	if n <= 0 || s == "" {
		return ""
	}
	i, c := 0, 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		w := cells(r)
		if w == 0 {
			i += size
			continue
		}
		if c+w > n {
			break
		}
		i += size
		c += w
	}
	return s[:i]
}

// ApplyTracking rewrites URLs to tracked links and appends an open pixel.
func ApplyTracking(htmlBody, pixel string, links map[string]string) string {
	if htmlBody == "" {
		return htmlBody
	}
	keys := make([]string, 0, len(links))
	for from := range links {
		if links[from] != "" {
			keys = append(keys, from)
		}
	}
	sort.Strings(keys)
	for _, from := range keys {
		repl := `<a href="` + html.EscapeString(links[from]) + `">` + html.EscapeString(from) + `</a>`
		htmlBody = strings.ReplaceAll(htmlBody, html.EscapeString(from), repl)
	}
	if pixel != "" {
		img := `<img src="` + html.EscapeString(pixel) + `" width="1" height="1" alt="">`
		if strings.Contains(htmlBody, "</body>") {
			htmlBody = strings.Replace(htmlBody, "</body>", img+"</body>", 1)
		} else {
			htmlBody += img
		}
	}
	return htmlBody
}

// PlainText drops tags. Used when inserting a snippet into the composer.
func PlainText(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		switch r {
		case '<':
			in = true
		case '>':
			in = false
		default:
			if !in {
				b.WriteRune(r)
			}
		}
	}
	return html.UnescapeString(strings.TrimSpace(b.String()))
}

// Relabel applies a label change locally before Gmail confirms the real id.
func Relabel(t Thread, name, mode string) Thread {
	name = strings.TrimSpace(name)
	token := "name:" + strings.ToLower(name)
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "add":
		if name != "" {
			t.Labels = with(t.Labels, token)
		}
	case "move":
		t.Labels = without(t.Labels, "INBOX")
		if name != "" {
			t.Labels = with(t.Labels, token)
		}
	case "remove":
		t.Labels = dropNamed(t.Labels, name, token)
	case "clear":
		kept := t.Labels[:0]
		for _, l := range t.Labels {
			if systemLabel(l) {
				kept = append(kept, l)
			}
		}
		t.Labels = kept
	}
	Derive(&t)
	return t
}

func dropNamed(labels []string, name, token string) []string {
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		if l == token || strings.EqualFold(l, name) {
			continue
		}
		out = append(out, l)
	}
	return out
}

func systemLabel(id string) bool {
	switch id {
	case "INBOX", "UNREAD", "STARRED", "IMPORTANT", "SENT", "DRAFT", "SPAM", "TRASH", "CHAT",
		"CATEGORY_PERSONAL", "CATEGORY_SOCIAL", "CATEGORY_PROMOTIONS", "CATEGORY_UPDATES", "CATEGORY_FORUMS":
		return true
	default:
		return false
	}
}

func labelsFor(split Split) []string {
	switch split {
	case Important:
		return []string{"INBOX"}
	case Other:
		return []string{"INBOX", "CATEGORY_PROMOTIONS"}
	case Starred:
		return []string{"STARRED"}
	case Drafts:
		return []string{"DRAFT"}
	case Sent:
		return []string{"SENT"}
	case SpamBox:
		return []string{"SPAM"}
	case TrashBox:
		return []string{"TRASH"}
	default:
		return nil
	}
}
