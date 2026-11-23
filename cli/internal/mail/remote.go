package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	listPageSize = 50
	listMaxPages = 20
)

// listQuery follows nextPageToken. The first rich threads are fetched with
// metadata; later pages are id and snippet so a large mailbox still finishes.
func (g *Gmail) listQuery(ctx context.Context, q string, rich int) ([]Thread, error) {
	if rich < 0 {
		rich = 0
	}
	page := ""
	seen := map[string]bool{}
	var out []Thread
	for n := 0; n < listMaxPages; n++ {
		if page != "" {
			if seen[page] {
				break
			}
			seen[page] = true
		}
		v := url.Values{"q": {q}, "maxResults": {fmt.Sprint(listPageSize)}}
		if page != "" {
			v.Set("pageToken", page)
		}
		raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads?"+v.Encode())
		if err != nil {
			return nil, err
		}
		var list struct {
			NextPageToken string `json:"nextPageToken"`
			Threads       []struct {
				ID      string `json:"id"`
				Snippet string `json:"snippet"`
			} `json:"threads"`
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
		meta := url.Values{"format": {"metadata"}}
		for _, h := range []string{"From", "To", "Cc", "Subject", "Reply-To", "List-Unsubscribe", "List-Unsubscribe-Post"} {
			meta.Add("metadataHeaders", h)
		}
		for _, t := range list.Threads {
			if len(out) < rich {
				body, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(t.ID)+"?"+meta.Encode())
				th, decErr := DecodeThread(body)
				if err != nil || decErr != nil {
					th = Thread{ID: t.ID, Snippet: t.Snippet}
				}
				if th.ID == "" {
					th.ID = t.ID
				}
				if th.Snippet == "" {
					th.Snippet = t.Snippet
				}
				out = append(out, th)
				continue
			}
			out = append(out, Thread{ID: t.ID, Snippet: t.Snippet})
		}
		if list.NextPageToken == "" {
			break
		}
		page = list.NextPageToken
	}
	return out, nil
}

// Search runs a Gmail query and follows nextPageToken the same way List does.
func (g *Gmail) Search(ctx context.Context, q string) ([]Thread, error) {
	q = strings.TrimSpace(q)
	if q == "" {
		return nil, fmt.Errorf("empty search")
	}
	return g.listQuery(ctx, q, 50)
}

// ApplyLabel creates the label when it does not exist. mode is add, remove, move, or clear.
func (g *Gmail) ApplyLabel(ctx context.Context, threadID, name, mode string) error {
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/labels")
	if err != nil {
		return err
	}
	var list struct {
		Labels []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return err
	}
	byName := map[string]string{}
	known := map[string]bool{}
	var userIDs []string
	for _, l := range list.Labels {
		byName[strings.ToLower(l.Name)] = l.ID
		known[l.ID] = true
		if !systemLabel(l.ID) {
			userIDs = append(userIDs, l.ID)
		}
	}
	resolve := func(name string) string {
		name = strings.TrimSpace(name)
		if name == "" {
			return ""
		}
		if id := byName[strings.ToLower(name)]; id != "" {
			return id
		}
		if known[name] {
			return name
		}
		return ""
	}
	var add, remove []string
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "clear":
		remove = userIDs
	case "remove":
		id := resolve(name)
		if id == "" {
			return fmt.Errorf("no label %s", name)
		}
		remove = []string{id}
	case "add", "move":
		id := resolve(name)
		if id == "" {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("label needs a name")
			}
			created, err := g.postJSON(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/labels", map[string]string{"name": strings.TrimSpace(name)})
			if err != nil {
				return err
			}
			var got struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(created, &got); err != nil {
				return err
			}
			id = got.ID
		}
		if id == "" {
			return fmt.Errorf("label was not created")
		}
		add = []string{id}
		if mode == "move" || strings.EqualFold(mode, "move") {
			remove = []string{"INBOX"}
		}
	default:
		return fmt.Errorf("unknown label mode %s", mode)
	}
	if len(add)+len(remove) == 0 {
		return nil
	}
	return g.ModifyLabels(ctx, threadID, add, remove)
}

// UnsubscribeThread asks Gmail to unsubscribe, and falls back to one-click List-Unsubscribe.
func (g *Gmail) UnsubscribeThread(ctx context.Context, threadID string) error {
	th, err := g.threadHeaders(ctx, threadID)
	if err != nil {
		return err
	}
	if th.LastAPIID == "" {
		return fmt.Errorf("no message to unsubscribe")
	}
	_, err = g.postJSON(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/messages/"+url.PathEscape(th.LastAPIID)+"/unsubscribe", nil)
	if err == nil {
		return nil
	}
	if th.ListUnsub == "" {
		return err
	}
	if clickErr := g.oneClick(ctx, th.ListUnsub, th.ListUnsubPost); clickErr == nil {
		return nil
	}
	return err
}

func (g *Gmail) threadHeaders(ctx context.Context, id string) (Thread, error) {
	meta := url.Values{"format": {"metadata"}}
	for _, h := range []string{"From", "List-Unsubscribe", "List-Unsubscribe-Post"} {
		meta.Add("metadataHeaders", h)
	}
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?"+meta.Encode())
	if err != nil {
		return Thread{}, err
	}
	return DecodeThread(raw)
}

func (g *Gmail) oneClick(ctx context.Context, header, postHeader string) error {
	rawURL := firstHTTP(header)
	if rawURL == "" {
		return fmt.Errorf("no unsubscribe url")
	}
	method := http.MethodGet
	var body io.Reader
	if strings.Contains(strings.ToLower(postHeader), "one-click") {
		method = http.MethodPost
		body = strings.NewReader("List-Unsubscribe=One-Click")
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return err
	}
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	res, err := g.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return &APIError{Op: "unsubscribe", Status: res.StatusCode}
	}
	return nil
}

func firstHTTP(header string) string {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if i := strings.Index(part, "<"); i >= 0 {
			if j := strings.Index(part[i:], ">"); j >= 0 {
				part = part[i+1 : i+j]
			}
		}
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "http://") || strings.HasPrefix(part, "https://") {
			return part
		}
	}
	return ""
}

func (g *Gmail) postJSON(ctx context.Context, rawURL string, body any) ([]byte, error) {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, r)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		return nil, &APIError{Op: "post", Status: res.StatusCode}
	}
	return b, nil
}

// Events lists upcoming primary-calendar events as threads.
func (g *Gmail) Events(ctx context.Context) ([]Thread, error) {
	q := url.Values{
		"maxResults":   {"25"},
		"singleEvents": {"true"},
		"orderBy":      {"startTime"},
		"timeMin":      {time.Now().UTC().Format(time.RFC3339)},
	}
	raw, err := g.get(ctx, "https://www.googleapis.com/calendar/v3/calendars/primary/events?"+q.Encode())
	if err != nil {
		return nil, err
	}
	var page struct {
		Items []struct {
			ID       string `json:"id"`
			Summary  string `json:"summary"`
			Location string `json:"location"`
			Start    struct {
				DateTime string `json:"dateTime"`
				Date     string `json:"date"`
			} `json:"start"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, err
	}
	out := make([]Thread, 0, len(page.Items))
	for _, ev := range page.Items {
		when := ev.Start.DateTime
		if when == "" {
			when = ev.Start.Date
		}
		out = append(out, Thread{
			ID:      "cal:" + ev.ID,
			Sender:  when,
			Subject: ev.Summary,
			Snippet: ev.Location,
			Body:    strings.TrimSpace(ev.Summary + "\n" + when + "\n" + ev.Location),
			Split:   Calendar,
		})
	}
	return out, nil
}

// Spaces lists Chat spaces and the latest message text.
func (g *Gmail) Spaces(ctx context.Context) ([]Thread, error) {
	raw, err := g.get(ctx, "https://chat.googleapis.com/v1/spaces?pageSize=20")
	if err != nil {
		return nil, err
	}
	var page struct {
		Spaces []struct {
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
		} `json:"spaces"`
	}
	if err := json.Unmarshal(raw, &page); err != nil {
		return nil, err
	}
	out := make([]Thread, 0, len(page.Spaces))
	for _, sp := range page.Spaces {
		title := sp.DisplayName
		if title == "" {
			title = sp.Name
		}
		text := g.latestChat(ctx, sp.Name)
		out = append(out, Thread{
			ID:      "chat:" + sp.Name,
			Sender:  title,
			Subject: text,
			Snippet: text,
			Body:    title + "\n\n" + text,
			Split:   Chat,
		})
	}
	return out, nil
}

func (g *Gmail) latestChat(ctx context.Context, name string) string {
	if name == "" {
		return ""
	}
	raw, err := g.get(ctx, "https://chat.googleapis.com/v1/"+name+"/messages?pageSize=1&orderBy=createTime%20desc")
	if err != nil {
		return ""
	}
	var page struct {
		Messages []struct {
			Text          string `json:"text"`
			FormattedText string `json:"formattedText"`
			ArgumentText  string `json:"argumentText"`
		} `json:"messages"`
	}
	if json.Unmarshal(raw, &page) != nil || len(page.Messages) == 0 {
		return ""
	}
	m := page.Messages[0]
	for _, s := range []string{m.Text, m.ArgumentText, m.FormattedText} {
		if strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}
