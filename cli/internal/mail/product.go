package mail

import (
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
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
