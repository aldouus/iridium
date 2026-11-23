package mail

import (
	"encoding/base64"
	"encoding/json"
	"html"
	"regexp"
	"strings"
)

// DecodeThread parses a Gmail threads.get JSON body into a Thread.
// Nested multipart trees are walked. HTML-only parts become text instead of
// falling through to the snippet. Attachment bytes are kept when Gmail inlined
// them; otherwise MsgID and APIID are set so the caller can fetch them.
func DecodeThread(raw []byte) (Thread, error) {
	var doc struct {
		ID       string `json:"id"`
		Snippet  string `json:"snippet"`
		Messages []gMsg `json:"messages"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Thread{}, err
	}
	th := Thread{ID: doc.ID, Snippet: doc.Snippet}
	if len(doc.Messages) == 0 {
		return th, nil
	}
	var body strings.Builder
	for i, m := range doc.Messages {
		from := gHeader(m.Payload.Headers, "From")
		to := gHeader(m.Payload.Headers, "To")
		cc := gHeader(m.Payload.Headers, "Cc")
		subj := gHeader(m.Payload.Headers, "Subject")
		date := gHeader(m.Payload.Headers, "Date")
		if i == 0 {
			th.Sender = from
			th.To = to
			th.Cc = cc
			th.Subject = subj
			if th.Snippet == "" {
				th.Snippet = m.Snippet
			}
		}
		if hasLabel(m.LabelIDs, "UNREAD") {
			th.Unread = true
		}
		if hasLabel(m.LabelIDs, "STARRED") {
			th.Starred = true
		}
		plain, htmlText, atts := walkPart(m.Payload, m.ID)
		text := plain
		if text == "" && htmlText != "" {
			text = HTMLToText(htmlText)
		}
		if text == "" {
			text = m.Snippet
		}
		if body.Len() > 0 {
			body.WriteString("\n\n")
		}
		if from != "" {
			body.WriteString(from)
			body.WriteByte('\n')
		}
		if date != "" {
			body.WriteString(date)
			body.WriteString("\n\n")
		}
		body.WriteString(text)
		th.Attachments = append(th.Attachments, atts...)
		if i == len(doc.Messages)-1 {
			th.LastAPIID = m.ID
			th.ListUnsub = gHeader(m.Payload.Headers, "List-Unsubscribe")
			th.ListUnsubPost = gHeader(m.Payload.Headers, "List-Unsubscribe-Post")
			th.LastFrom = from
			th.LastTo = to
			th.LastCc = cc
			th.ReplyTo = gHeader(m.Payload.Headers, "Reply-To")
			th.MessageID = gHeader(m.Payload.Headers, "Message-ID")
			if th.MessageID == "" {
				th.MessageID = gHeader(m.Payload.Headers, "Message-Id")
			}
			th.References = gHeader(m.Payload.Headers, "References")
		}
	}
	th.Body = strings.TrimSpace(body.String())
	if th.Body == "" {
		th.Body = th.Snippet
	}
	seen := map[string]bool{}
	for _, m := range doc.Messages {
		for _, id := range m.LabelIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			th.Labels = append(th.Labels, id)
		}
	}
	Derive(&th)
	return th, nil
}

type gMsg struct {
	ID       string   `json:"id"`
	Snippet  string   `json:"snippet"`
	LabelIDs []string `json:"labelIds"`
	Payload  gPart    `json:"payload"`
}

type gPart struct {
	MimeType string `json:"mimeType"`
	Filename string `json:"filename"`
	Headers  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
	Body struct {
		Data         string `json:"data"`
		AttachmentID string `json:"attachmentId"`
		Size         int    `json:"size"`
	} `json:"body"`
	Parts []gPart `json:"parts"`
}

func walkPart(p gPart, msgID string) (plain, htmlText string, atts []Attachment) {
	if len(p.Parts) > 0 {
		for _, c := range p.Parts {
			cp, ch, ca := walkPart(c, msgID)
			if plain == "" {
				plain = cp
			}
			if htmlText == "" {
				htmlText = ch
			}
			atts = append(atts, ca...)
		}
		return plain, htmlText, atts
	}
	data := decodeB64(p.Body.Data)
	mt := strings.ToLower(p.MimeType)
	switch {
	case strings.HasPrefix(mt, "text/plain"):
		return string(data), "", nil
	case strings.HasPrefix(mt, "text/html"):
		return "", string(data), nil
	}
	if p.Filename == "" && p.Body.AttachmentID == "" && !strings.HasPrefix(mt, "image/") && len(data) == 0 {
		return "", "", nil
	}
	if mt == "" {
		mt = "application/octet-stream"
	}
	disp := strings.ToLower(gHeader(p.Headers, "Content-Disposition"))
	cid := strings.Trim(gHeader(p.Headers, "Content-ID"), "<> \t")
	inline := strings.HasPrefix(disp, "inline") || cid != ""
	if strings.HasPrefix(mt, "image/") && !strings.HasPrefix(disp, "attachment") {
		inline = true
	}
	name := p.Filename
	if name == "" {
		name = "attachment"
	}
	atts = append(atts, Attachment{
		Filename: name,
		Mime:     mt,
		Data:     data,
		CID:      cid,
		Inline:   inline,
		MsgID:    msgID,
		APIID:    p.Body.AttachmentID,
		Size:     p.Body.Size,
	})
	return "", "", atts
}

func gHeader(hs []struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}, name string) string {
	for _, h := range hs {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

func decodeB64(s string) []byte {
	if s == "" {
		return nil
	}
	if raw, err := base64.RawURLEncoding.DecodeString(s); err == nil {
		return raw
	}
	if raw, err := base64.URLEncoding.DecodeString(s); err == nil {
		return raw
	}
	if raw, err := base64.StdEncoding.DecodeString(s); err == nil {
		return raw
	}
	return nil
}

var (
	reScript = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reStyle  = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reBr     = regexp.MustCompile(`(?i)<br\s*/?>`)
	reBlock  = regexp.MustCompile(`(?i)</(p|div|tr|h[1-6]|li|blockquote|table)>`)
	reTag    = regexp.MustCompile(`(?s)<[^>]+>`)
)

// HTMLToText is a small converter for HTML-only mail bodies.
func HTMLToText(s string) string {
	s = reScript.ReplaceAllString(s, "")
	s = reStyle.ReplaceAllString(s, "")
	s = reBr.ReplaceAllString(s, "\n")
	s = reBlock.ReplaceAllString(s, "\n")
	s = reTag.ReplaceAllString(s, "")
	s = html.UnescapeString(s)
	var lines []string
	for _, ln := range strings.Split(s, "\n") {
		ln = strings.Join(strings.Fields(ln), " ")
		if ln == "" {
			continue
		}
		lines = append(lines, ln)
	}
	return strings.Join(lines, "\n")
}
