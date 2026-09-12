package gmail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type Thread struct {
	ID      string `json:"id"`
	Sender  string `json:"sender"`
	To      string `json:"to"`
	Cc      string `json:"cc"`
	Subject string `json:"subject"`
	Snippet string `json:"snippet"`
	Body    string `json:"body"`
	Unread  bool   `json:"unread"`
	Starred bool   `json:"starred"`
	Split   string `json:"split,omitempty"`
}

type SendRequest struct {
	ThreadID string `json:"thread_id"`
	To       string `json:"to"`
	Cc       string `json:"cc"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	ReplyAll bool   `json:"reply_all"`
	AndDone  bool   `json:"and_done"`
}

var splitQuery = map[string]string{
	"important": "in:inbox -category:promotions -category:social -category:updates -category:forums",
	"other":     "in:inbox (category:promotions OR category:social OR category:updates OR category:forums)",
	"starred":   "is:starred",
	"drafts":    "in:drafts",
	"sent":      "in:sent",
	"done":      "-in:inbox -in:spam -in:trash -in:drafts",
	"reminders": "label:snoozed",
	"muted":     "is:muted",
	"spam":      "in:spam",
	"trash":     "in:trash",
	"all":       "-in:spam -in:trash",
}

func (c *Client) ListThreads(ctx context.Context, accessToken, split string) ([]Thread, error) {
	q, ok := splitQuery[split]
	if !ok {
		return nil, fmt.Errorf("unknown split")
	}
	raw, err := c.get(ctx, c.base()+"/gmail/v1/users/me/threads?"+url.Values{
		"q":          {q},
		"maxResults": {"50"},
	}.Encode(), accessToken)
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
		th, err := c.GetThread(ctx, accessToken, t.ID)
		if err != nil {
			th = Thread{ID: t.ID, Snippet: t.Snippet}
		}
		th.Split = split
		out = append(out, th)
	}
	return out, nil
}

func (c *Client) GetThread(ctx context.Context, accessToken, id string) (Thread, error) {
	raw, err := c.get(ctx, c.base()+"/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?format=full", accessToken)
	if err != nil {
		return Thread{}, err
	}
	return parseThread(id, raw)
}

func (c *Client) ModifyThread(ctx context.Context, accessToken, id, action string) error {
	add, remove := labelsFor(action)
	if len(add) == 0 && len(remove) == 0 {
		return nil
	}
	_, err := c.do(ctx, http.MethodPost, c.base()+"/gmail/v1/users/me/threads/"+url.PathEscape(id)+"/modify", accessToken, map[string]any{
		"addLabelIds":    add,
		"removeLabelIds": remove,
	})
	return err
}

func (c *Client) SendMail(ctx context.Context, accessToken string, req SendRequest) error {
	var b strings.Builder
	fmt.Fprintf(&b, "To: %s\r\n", req.To)
	if req.Cc != "" {
		fmt.Fprintf(&b, "Cc: %s\r\n", req.Cc)
	}
	fmt.Fprintf(&b, "Subject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s", req.Subject, req.Body)
	payload := map[string]any{"raw": encodeRaw(b.String())}
	if req.ThreadID != "" {
		payload["threadId"] = req.ThreadID
	}
	if _, err := c.do(ctx, http.MethodPost, c.base()+"/gmail/v1/users/me/messages/send", accessToken, payload); err != nil {
		return err
	}
	if req.AndDone && req.ThreadID != "" {
		return c.ModifyThread(ctx, accessToken, req.ThreadID, "done")
	}
	return nil
}

func labelsFor(action string) (add, remove []string) {
	switch action {
	case "done":
		return nil, []string{"INBOX", "UNREAD"}
	case "undone":
		return []string{"INBOX"}, nil
	case "star":
		return []string{"STARRED"}, nil
	case "unstar":
		return nil, []string{"STARRED"}
	case "read":
		return nil, []string{"UNREAD"}
	case "unread":
		return []string{"UNREAD"}, nil
	case "trash":
		return []string{"TRASH"}, []string{"INBOX"}
	case "spam":
		return []string{"SPAM"}, []string{"INBOX"}
	case "mute":
		return nil, []string{"INBOX"}
	default:
		return nil, nil
	}
}

func parseThread(id string, raw []byte) (Thread, error) {
	var payload struct {
		ID       string `json:"id"`
		Messages []struct {
			Snippet  string   `json:"snippet"`
			LabelIDs []string `json:"labelIds"`
			Payload  struct {
				Headers []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"headers"`
				Body struct {
					Data string `json:"data"`
				} `json:"body"`
				Parts []struct {
					MimeType string `json:"mimeType"`
					Body     struct {
						Data string `json:"data"`
					} `json:"body"`
				} `json:"parts"`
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
	if th.ID == "" {
		th.ID = id
	}
	var b strings.Builder
	for _, m := range payload.Messages {
		fmt.Fprintf(&b, "%s\n%s\n\n%s\n\n", header(m.Payload.Headers, "From"), header(m.Payload.Headers, "Date"), messageText(m.Payload.Body.Data, m.Payload.Parts))
	}
	th.Body = strings.TrimSpace(b.String())
	if th.Body == "" {
		th.Body = last.Snippet
	}
	return th, nil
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

func messageText(body string, parts []struct {
	MimeType string `json:"mimeType"`
	Body     struct {
		Data string `json:"data"`
	} `json:"body"`
}) string {
	if body != "" {
		if s := decodeB64(body); s != "" {
			return s
		}
	}
	for _, p := range parts {
		if strings.HasPrefix(p.MimeType, "text/plain") {
			if s := decodeB64(p.Body.Data); s != "" {
				return s
			}
		}
	}
	return ""
}

func decodeB64(s string) string {
	raw, err := base64.URLEncoding.DecodeString(s)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(s)
	}
	if err != nil {
		return ""
	}
	return string(raw)
}
