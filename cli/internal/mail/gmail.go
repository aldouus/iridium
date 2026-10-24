package mail

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

type Gmail struct {
	Token  string
	HTTP   *http.Client
	splitQ map[Split]string
}

func NewGmail(token string) *Gmail {
	return &Gmail{
		Token: token,
		HTTP:  &http.Client{Timeout: 20 * time.Second},
		splitQ: map[Split]string{
			Important: "in:inbox -category:promotions -category:social -category:updates -category:forums",
			Other:     "in:inbox (category:promotions OR category:social OR category:updates OR category:forums)",
			Starred:   "is:starred",
			Drafts:    "in:drafts",
			Sent:      "in:sent",
			Done:      "-in:inbox -in:spam -in:trash -in:drafts",
			Reminders: "label:snoozed",
			Muted:     "is:muted",
			SpamBox:   "in:spam",
			TrashBox:  "in:trash",
			All:       "-in:spam -in:trash",
		},
	}
}

func (g *Gmail) List(ctx context.Context, split Split) ([]Thread, error) {
	q := g.splitQ[split]
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads?"+url.Values{
		"q":          {q},
		"maxResults": {"50"},
	}.Encode())
	if err != nil {
		return nil, err
	}
	var list struct {
		Threads []struct {
			ID      string `json:"id"`
			Snippet string `json:"snippet"`
		} `json:"threads"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := make([]Thread, 0, len(list.Threads))
	for _, t := range list.Threads {
		th, err := g.Get(ctx, t.ID)
		if err != nil {
			th = Thread{ID: t.ID, Snippet: t.Snippet, Split: split}
		}
		th.Split = split
		out = append(out, th)
	}
	return out, nil
}

type mimeBody struct {
	Data         string `json:"data"`
	AttachmentID string `json:"attachmentId"`
	Size         int    `json:"size"`
}

type mimePart struct {
	MimeType string     `json:"mimeType"`
	Filename string     `json:"filename"`
	Body     mimeBody   `json:"body"`
	Parts    []mimePart `json:"parts"`
}

type extracted struct {
	plain string
	html  string
	atts  []Attachment
}

func (g *Gmail) Get(ctx context.Context, id string) (Thread, error) {
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?format=full")
	if err != nil {
		return Thread{}, err
	}
	var payload struct {
		ID       string `json:"id"`
		Messages []struct {
			ID       string   `json:"id"`
			Snippet  string   `json:"snippet"`
			LabelIDs []string `json:"labelIds"`
			Payload  struct {
				MimeType string `json:"mimeType"`
				Filename string `json:"filename"`
				Headers  []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"headers"`
				Body  mimeBody   `json:"body"`
				Parts []mimePart `json:"parts"`
			} `json:"payload"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return Thread{}, err
	}
	if len(payload.Messages) == 0 {
		return Thread{ID: id}, nil
	}
	first := payload.Messages[0]
	last := payload.Messages[len(payload.Messages)-1]
	th := Thread{
		ID:      payload.ID,
		Sender:  header(first.Payload.Headers, "From"),
		To:      header(first.Payload.Headers, "To"),
		Cc:      header(first.Payload.Headers, "Cc"),
		Subject: header(first.Payload.Headers, "Subject"),
		Snippet: first.Snippet,
		Unread:  hasLabel(first.LabelIDs, "UNREAD"),
		Starred: hasLabel(first.LabelIDs, "STARRED"),
	}
	var b strings.Builder
	th.Messages = make([]Message, 0, len(payload.Messages))
	for _, m := range payload.Messages {
		root := mimePart{MimeType: m.Payload.MimeType, Filename: m.Payload.Filename, Body: m.Payload.Body, Parts: m.Payload.Parts}
		e := extractRoot(root)
		for i := range e.atts {
			e.atts[i].MessageID = m.ID
		}
		msg := Message{
			ID:          m.ID,
			From:        header(m.Payload.Headers, "From"),
			To:          header(m.Payload.Headers, "To"),
			Date:        header(m.Payload.Headers, "Date"),
			Body:        e.plain,
			HTML:        strings.TrimSpace(e.plain) == "" && e.html != "",
			Attachments: e.atts,
		}
		if msg.HTML {
			msg.Body = e.html
		}
		if strings.TrimSpace(msg.Body) == "" {
			msg.Body = m.Snippet
		}
		msg = msg.Normalized()
		th.Messages = append(th.Messages, msg)
		text := messageText(m.Payload.MimeType, m.Payload.Body.Data, m.Payload.Parts)
		if text == "" {
			text = msg.Body
		}
		fmt.Fprintf(&b, "%s\n%s\n\n%s\n\n", msg.From, msg.Date, text)
	}
	th.Body = strings.TrimSpace(b.String())
	if th.Body == "" {
		th.Body = last.Snippet
	}
	return th.sanitized(), nil
}

// WriteAttachment streams a Gmail attachmentId payload to w. It does not use the
// 4MiB JSON cap on get, and it is not called from Get or List.
func (g *Gmail) WriteAttachment(ctx context.Context, messageID, attachmentID string, w io.Writer) error {
	if messageID == "" || attachmentID == "" {
		return fmt.Errorf("attachment download failed")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://gmail.googleapis.com/gmail/v1/users/me/messages/"+url.PathEscape(messageID)+"/attachments/"+url.PathEscape(attachmentID), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	res, err := g.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		io.Copy(io.Discard, res.Body)
		return fmt.Errorf("gmail: %s", res.Status)
	}
	tmp, err := os.CreateTemp("", "iridium-b64-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if err := extractJSONStringField(res.Body, "data", tmp); err != nil {
		return err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	n, err := decodeB64Reader(tmp, w)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("attachment download failed")
	}
	return nil
}

func (g *Gmail) Modify(ctx context.Context, id string, act Action) error {
	add, remove := []string{}, []string{}
	switch act {
	case ActDone:
		remove = []string{"INBOX", "UNREAD"}
	case ActUndone:
		add = []string{"INBOX"}
	case ActStar:
		add = []string{"STARRED"}
	case ActUnstar:
		remove = []string{"STARRED"}
	case ActRead:
		remove = []string{"UNREAD"}
	case ActUnread:
		add = []string{"UNREAD"}
	case ActTrash:
		add = []string{"TRASH"}
		remove = []string{"INBOX"}
	case ActSpam:
		add = []string{"SPAM"}
		remove = []string{"INBOX"}
	case ActMute:
		remove = []string{"INBOX"}
	default:
		return nil
	}
	body, _ := json.Marshal(map[string]any{"addLabelIds": add, "removeLabelIds": remove})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"/modify", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := g.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("gmail modify: %s", res.Status)
	}
	return nil
}

func (g *Gmail) Send(ctx context.Context, req SendReq) error {
	var b strings.Builder
	fmt.Fprintf(&b, "To: %s\r\n", req.To)
	if req.Cc != "" {
		fmt.Fprintf(&b, "Cc: %s\r\n", req.Cc)
	}
	fmt.Fprintf(&b, "Subject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s", req.Subject, req.Body)
	payload := map[string]any{"raw": base64.URLEncoding.EncodeToString([]byte(b.String()))}
	if req.ThreadID != "" {
		payload["threadId"] = req.ThreadID
	}
	body, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/messages/send", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+g.Token)
	httpReq.Header.Set("Content-Type", "application/json")
	res, err := g.HTTP.Do(httpReq)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("gmail send: %s", res.Status)
	}
	if req.AndDone && req.ThreadID != "" {
		return g.Modify(ctx, req.ThreadID, ActDone)
	}
	return nil
}

func (g *Gmail) Undo(_ context.Context) error {
	return fmt.Errorf("nothing to undo")
}

func (g *Gmail) get(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	res, err := g.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("gmail: %s", res.Status)
	}
	return b, nil
}

func header(hs []struct {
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

func hasLabel(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func messageText(mimeType, body string, parts []mimePart) string {
	e := extractRoot(mimePart{MimeType: mimeType, Body: mimeBody{Data: body}, Parts: parts})
	if strings.TrimSpace(e.plain) != "" {
		return Sanitizer{}.String(strings.TrimSpace(e.plain))
	}
	return Sanitizer{}.String(richText{}.html(e.html))
}

func extractRoot(root mimePart) extracted {
	var e extracted
	root.collect(&e)
	if e.plain == "" && e.html == "" && root.Body.Data != "" && len(root.Parts) == 0 {
		s := decodeB64(root.Body.Data)
		if strings.HasPrefix(strings.ToLower(root.MimeType), "text/html") {
			e.html = s
		} else {
			e.plain = s
		}
	}
	return e
}

func (p mimePart) collect(e *extracted) {
	mt := strings.ToLower(strings.TrimSpace(p.MimeType))
	if p.Filename != "" {
		e.atts = append(e.atts, p.attachment())
		return
	}
	if strings.HasPrefix(mt, "text/plain") {
		if s := decodeB64(p.Body.Data); s != "" && e.plain == "" {
			e.plain = s
		}
	} else if strings.HasPrefix(mt, "text/html") {
		if s := decodeB64(p.Body.Data); s != "" && e.html == "" {
			e.html = s
		}
	} else if p.Body.AttachmentID != "" && !strings.HasPrefix(mt, "multipart/") {
		e.atts = append(e.atts, p.attachment())
		return
	}
	for i := range p.Parts {
		p.Parts[i].collect(e)
	}
}

func (p mimePart) attachment() Attachment {
	s := Sanitizer{}
	name := s.Filename(p.Filename)
	att := Attachment{
		Filename:     name,
		MimeType:     p.MimeType,
		Size:         p.Body.Size,
		AttachmentID: p.Body.AttachmentID,
	}
	if p.Body.Data != "" {
		raw, err := decodeB64Bytes(p.Body.Data)
		if err == nil {
			att.Data = raw
			if att.Size == 0 {
				att.Size = len(att.Data)
			}
		}
	}
	return att
}

func decodeB64(s string) string {
	raw, err := decodeB64Bytes(s)
	if err != nil {
		return ""
	}
	return string(raw)
}

func decodeB64Bytes(s string) ([]byte, error) {
	for _, enc := range []*base64.Encoding{
		base64.URLEncoding,
		base64.RawURLEncoding,
		base64.StdEncoding,
		base64.RawStdEncoding,
	} {
		if raw, err := enc.DecodeString(s); err == nil {
			return raw, nil
		}
	}
	return nil, fmt.Errorf("base64 decode")
}

func decodeB64Reader(r io.ReadSeeker, w io.Writer) (int64, error) {
	tmp, err := os.CreateTemp("", "iridium-bin-*")
	if err != nil {
		return 0, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	var last error
	for _, enc := range []*base64.Encoding{
		base64.URLEncoding,
		base64.RawURLEncoding,
		base64.StdEncoding,
		base64.RawStdEncoding,
	} {
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			return 0, err
		}
		if err := tmp.Truncate(0); err != nil {
			return 0, err
		}
		if _, err := tmp.Seek(0, io.SeekStart); err != nil {
			return 0, err
		}
		n, err := io.Copy(tmp, base64.NewDecoder(enc, r))
		if err == nil {
			if _, err := tmp.Seek(0, io.SeekStart); err != nil {
				return 0, err
			}
			wn, werr := io.Copy(w, tmp)
			if werr != nil {
				return wn, werr
			}
			return n, nil
		}
		last = err
	}
	if last == nil {
		last = fmt.Errorf("base64 decode")
	}
	return 0, last
}

func extractJSONStringField(r io.Reader, key string, w io.Writer) error {
	br := bufio.NewReader(r)
	needle := []byte(`"` + key + `"`)
	var window []byte
	for {
		b, err := br.ReadByte()
		if err != nil {
			if err == io.EOF {
				return fmt.Errorf("gmail attachment: missing %s", key)
			}
			return err
		}
		window = append(window, b)
		if len(window) > len(needle) {
			window = window[len(window)-len(needle):]
		}
		if !bytes.Equal(window, needle) {
			continue
		}
		if err := skipJSONColon(br); err != nil {
			return err
		}
		q, err := br.ReadByte()
		if err != nil {
			return err
		}
		if q != '"' {
			return fmt.Errorf("gmail attachment: %s not a string", key)
		}
		for {
			c, err := br.ReadByte()
			if err != nil {
				return err
			}
			if c == '\\' {
				n, err := br.ReadByte()
				if err != nil {
					return err
				}
				if n == '"' || n == '\\' || n == '/' {
					if _, err := w.Write([]byte{n}); err != nil {
						return err
					}
					continue
				}
				if _, err := w.Write([]byte{c, n}); err != nil {
					return err
				}
				continue
			}
			if c == '"' {
				return nil
			}
			if _, err := w.Write([]byte{c}); err != nil {
				return err
			}
		}
	}
}

func skipJSONColon(br *bufio.Reader) error {
	for {
		c, err := br.ReadByte()
		if err != nil {
			return err
		}
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			continue
		}
		if c == ':' {
			for {
				c, err = br.ReadByte()
				if err != nil {
					return err
				}
				if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
					continue
				}
				return br.UnreadByte()
			}
		}
		return fmt.Errorf("gmail attachment: expected ':'")
	}
}
