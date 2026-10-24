package mail

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

type richText struct{}

func (m Message) Normalized() Message {
	r := richText{}
	s := Sanitizer{}
	raw := m.Body
	if m.HTML {
		raw = r.html(m.Body)
		m.HTML = false
	}
	raw = s.String(raw)
	m.From = s.String(m.From)
	m.To = s.String(m.To)
	m.Cc = s.String(m.Cc)
	m.Date = s.String(m.Date)
	if strings.TrimSpace(m.Quote) == "" {
		m.Body, m.Quote = r.quote(raw)
	} else {
		m.Body = strings.TrimSpace(raw)
		m.Quote = s.String(m.Quote)
	}
	m.Body = s.String(m.Body)
	m.Quote = s.String(m.Quote)
	for i := range m.Attachments {
		m.Attachments[i].Filename = s.Filename(m.Attachments[i].Filename)
	}
	return m
}

func (t Thread) sanitized() Thread {
	s := Sanitizer{}
	t.Subject = s.String(t.Subject)
	t.Sender = s.String(t.Sender)
	t.To = s.String(t.To)
	t.Cc = s.String(t.Cc)
	t.Snippet = s.String(t.Snippet)
	t.Body = s.String(t.Body)
	if len(t.Messages) > 0 {
		msgs := make([]Message, len(t.Messages))
		for i, msg := range t.Messages {
			msgs[i] = msg.Normalized()
		}
		t.Messages = msgs
	}
	return t
}

func (richText) quote(s string) (body, quote string) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	start := trailingQuoteStart(lines)
	if start < 0 {
		return strings.TrimSpace(s), ""
	}
	return strings.TrimSpace(strings.Join(lines[:start], "\n")), strings.TrimSpace(strings.Join(lines[start:], "\n"))
}

func trailingQuoteStart(lines []string) int {
	start := -1
	last := lastNonEmpty(lines)
	if last >= 0 && quotedLine(lines[last]) {
		i := last
		for i > 0 && (quotedLine(lines[i-1]) || strings.TrimSpace(lines[i-1]) == "") {
			i--
		}
		for i <= last && strings.TrimSpace(lines[i]) == "" {
			i++
		}
		if i <= last && quotedLine(lines[i]) {
			if i > 0 && wroteLine(lines[i-1]) {
				start = i - 1
			} else {
				start = i
			}
		}
	}
	for i, line := range lines {
		if originalMessage(line) {
			if start < 0 || i < start {
				start = i
			}
			break
		}
	}
	return start
}

func lastNonEmpty(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return i
		}
	}
	return -1
}

func quotedLine(s string) bool {
	return strings.HasPrefix(strings.TrimSpace(s), ">")
}

func wroteLine(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	return strings.HasPrefix(s, "on ") && strings.Contains(s, "wrote:")
}

func originalMessage(s string) bool {
	return strings.TrimSpace(s) == "-----Original Message-----"
}

func (richText) html(s string) string {
	if strings.TrimSpace(s) == "" {
		return ""
	}
	var b strings.Builder
	i := 0
	nl := true
	space := false
	inPre := false
	quotes := 0
	atLine := true
	writeNL := func() {
		b.WriteByte('\n')
		nl, space, atLine = true, false, true
	}
	writeRune := func(r rune) {
		if atLine && quotes > 0 && !(inPre && r == '\n') {
			for n := 0; n < quotes; n++ {
				b.WriteString("> ")
			}
			atLine = false
			nl, space = false, false
		}
		if r == '\n' {
			writeNL()
			return
		}
		b.WriteRune(r)
		nl, space, atLine = false, false, false
	}
	for i < len(s) {
		if s[i] == '<' {
			if !tagStart(s[i:]) {
				writeRune('<')
				i++
				continue
			}
			j := strings.IndexByte(s[i:], '>')
			if j < 0 {
				writeRune('<')
				i++
				continue
			}
			tag := s[i+1 : i+j]
			i += j + 1
			name, close := tagName(tag)
			switch name {
			case "script", "style":
				if !close {
					end := findCloser(s[i:], name)
					if end < 0 {
						continue
					}
					i += end
				}
			case "br":
				writeNL()
			case "p":
				if close && b.Len() > 0 {
					b.WriteString("\n\n")
					nl, space, atLine = true, false, true
				}
			case "blockquote":
				if close {
					if quotes > 0 {
						quotes--
					}
					if b.Len() > 0 && !nl {
						writeNL()
					}
				} else {
					if b.Len() > 0 && !nl {
						writeNL()
					}
					quotes++
				}
			case "pre":
				if close {
					inPre = false
					if b.Len() > 0 && !nl {
						writeNL()
					}
				} else {
					inPre = true
					if b.Len() > 0 && !nl {
						writeNL()
					}
				}
			case "div", "tr", "table", "h1", "h2", "h3", "h4", "h5", "h6":
				if b.Len() > 0 && !nl {
					writeNL()
				}
				space = false
			case "li":
				if !close {
					if !nl {
						writeNL()
					}
					writeRune('-')
					writeRune(' ')
				} else if !nl {
					writeNL()
				}
			}
			continue
		}
		if s[i] == '&' {
			ent, n := readEntity(s[i:])
			i += n
			for _, r := range ent {
				if inPre {
					writeRune(r)
					continue
				}
				if unicode.IsSpace(r) {
					if !nl && !space {
						writeRune(' ')
						space = true
					}
					continue
				}
				writeRune(r)
			}
			continue
		}
		r, w := utf8.DecodeRuneInString(s[i:])
		i += w
		if inPre {
			writeRune(r)
			continue
		}
		if unicode.IsSpace(r) {
			if !nl && !space {
				writeRune(' ')
				space = true
			}
			continue
		}
		writeRune(r)
	}
	return strings.TrimSpace(b.String())
}

func tagStart(s string) bool {
	if len(s) < 2 {
		return false
	}
	c := s[1]
	if c == '/' {
		return len(s) > 2 && tagNameByte(s[2])
	}
	return tagNameByte(c) || c == '!' || c == '?'
}

func tagNameByte(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func findCloser(s, name string) int {
	lower := strings.ToLower(s)
	needle := "</" + name
	i := 0
	for i < len(lower) {
		j := strings.Index(lower[i:], needle)
		if j < 0 {
			return -1
		}
		j += i
		k := j + len(needle)
		for k < len(s) && (s[k] == ' ' || s[k] == '\t' || s[k] == '\n' || s[k] == '\r') {
			k++
		}
		if k < len(s) && s[k] == '>' {
			return k + 1
		}
		i = j + 1
	}
	return -1
}

func tagName(tag string) (name string, close bool) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "", false
	}
	if tag[0] == '/' {
		close = true
		tag = tag[1:]
	}
	for i, r := range tag {
		if r == ' ' || r == '\t' || r == '\n' || r == '/' {
			tag = tag[:i]
			break
		}
	}
	return strings.ToLower(tag), close
}

func readEntity(s string) (string, int) {
	if len(s) < 3 || s[0] != '&' {
		return "&", 1
	}
	end := strings.IndexByte(s, ';')
	if end < 0 || end > 12 {
		return "&", 1
	}
	return html.UnescapeString(s[:end+1]), end + 1
}
