package mail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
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
	meta := url.Values{"format": {"metadata"}}
	for _, h := range []string{"From", "To", "Cc", "Subject", "Reply-To"} {
		meta.Add("metadataHeaders", h)
	}
	for _, t := range list.Threads {
		raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(t.ID)+"?"+meta.Encode())
		th, decErr := DecodeThread(raw)
		if err != nil || decErr != nil {
			th = Thread{ID: t.ID, Snippet: t.Snippet}
		}
		if th.Snippet == "" {
			th.Snippet = t.Snippet
		}
		th.Split = split
		out = append(out, th)
	}
	return out, nil
}

func (g *Gmail) Get(ctx context.Context, id string) (Thread, error) {
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?format=full")
	if err != nil {
		return Thread{}, err
	}
	th, err := DecodeThread(raw)
	if err != nil {
		return Thread{}, err
	}
	if th.ID == "" {
		th.ID = id
	}
	g.hydrate(ctx, &th)
	return th, nil
}

func (g *Gmail) hydrate(ctx context.Context, th *Thread) {
	const maxBytes = 4 << 20
	for i := range th.Attachments {
		a := &th.Attachments[i]
		if len(a.Data) > 0 || a.APIID == "" || a.MsgID == "" {
			continue
		}
		if a.Size > maxBytes {
			continue
		}
		raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/messages/"+url.PathEscape(a.MsgID)+"/attachments/"+url.PathEscape(a.APIID))
		if err != nil {
			continue
		}
		var body struct {
			Data string `json:"data"`
		}
		if json.Unmarshal(raw, &body) != nil {
			continue
		}
		a.Data = decodeB64(body.Data)
		if a.Size == 0 {
			a.Size = len(a.Data)
		}
	}
}

func (g *Gmail) Account(ctx context.Context) (string, []Alias, error) {
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/profile")
	if err != nil {
		return "", nil, err
	}
	var profile struct {
		EmailAddress string `json:"emailAddress"`
	}
	if err := json.Unmarshal(raw, &profile); err != nil {
		return "", nil, err
	}
	raw, err = g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/settings/sendAs")
	if err != nil {
		return profile.EmailAddress, []Alias{{Email: profile.EmailAddress, Primary: true, Default: true}}, nil
	}
	var list struct {
		SendAs []struct {
			SendAsEmail string `json:"sendAsEmail"`
			DisplayName string `json:"displayName"`
			IsDefault   bool   `json:"isDefault"`
			IsPrimary   bool   `json:"isPrimary"`
		} `json:"sendAs"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return profile.EmailAddress, nil, err
	}
	out := make([]Alias, 0, len(list.SendAs))
	for _, s := range list.SendAs {
		out = append(out, Alias{
			Email:   s.SendAsEmail,
			Name:    s.DisplayName,
			Default: s.IsDefault,
			Primary: s.IsPrimary,
		})
	}
	if len(out) == 0 && profile.EmailAddress != "" {
		out = []Alias{{Email: profile.EmailAddress, Primary: true, Default: true}}
	}
	return profile.EmailAddress, out, nil
}

func (g *Gmail) Modify(ctx context.Context, id string, act Action) error {
	add, remove, ok := LabelChange(act)
	if !ok {
		return &APIError{Op: string(act), Status: 400}
	}
	return g.ModifyLabels(ctx, id, add, remove)
}

func (g *Gmail) ModifyLabels(ctx context.Context, id string, add, remove []string) error {
	if add == nil {
		add = []string{}
	}
	if remove == nil {
		remove = []string{}
	}
	body, _ := json.Marshal(map[string]any{"addLabelIds": add, "removeLabelIds": remove})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"/modify", strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := g.client().Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return &APIError{Op: "modify", Status: res.StatusCode}
	}
	return nil
}

func (g *Gmail) Send(ctx context.Context, req SendReq) error {
	raw, err := BuildRaw(req)
	if err != nil {
		return err
	}
	msg := map[string]any{"raw": base64.RawURLEncoding.EncodeToString(raw)}
	if req.ThreadID != "" {
		msg["threadId"] = req.ThreadID
	}
	var payload any = msg
	endpoint := "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"
	if req.Draft {
		endpoint = "https://gmail.googleapis.com/gmail/v1/users/me/drafts"
		payload = map[string]any{"message": msg}
	}
	body, _ := json.Marshal(payload)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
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
		kind := "send"
		if req.Draft {
			kind = "draft"
		}
		return &APIError{Op: kind, Status: res.StatusCode}
	}
	if req.AndDone && !req.Draft && req.ThreadID != "" {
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
	res, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		return nil, &APIError{Op: "get", Status: res.StatusCode}
	}
	return b, nil
}

func (g *Gmail) client() *http.Client {
	if g.HTTP != nil {
		return g.HTTP
	}
	return http.DefaultClient
}

func (g *Gmail) HistoryID(ctx context.Context) (string, error) {
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/profile")
	if err != nil {
		return "", err
	}
	var prof struct {
		HistoryID string `json:"historyId"`
	}
	if err := json.Unmarshal(raw, &prof); err != nil {
		return "", err
	}
	if prof.HistoryID == "" {
		return "", fmt.Errorf("gmail: empty history id")
	}
	return prof.HistoryID, nil
}

func (g *Gmail) Changed(ctx context.Context, start string) (ids, gone []string, latest string, err error) {
	q := url.Values{"startHistoryId": {start}}
	for _, typ := range []string{"messageAdded", "messageDeleted", "labelAdded", "labelRemoved"} {
		q.Add("historyTypes", typ)
	}
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/history?"+q.Encode())
	if err != nil {
		return nil, nil, "", err
	}
	var doc struct {
		HistoryID string `json:"historyId"`
		History   []struct {
			MessagesAdded []struct {
				Message struct {
					ThreadID string `json:"threadId"`
				} `json:"message"`
			} `json:"messagesAdded"`
			MessagesDeleted []struct {
				Message struct {
					ThreadID string `json:"threadId"`
				} `json:"message"`
			} `json:"messagesDeleted"`
			LabelsAdded []struct {
				Message struct {
					ThreadID string `json:"threadId"`
				} `json:"message"`
			} `json:"labelsAdded"`
			LabelsRemoved []struct {
				Message struct {
					ThreadID string `json:"threadId"`
				} `json:"message"`
			} `json:"labelsRemoved"`
		} `json:"history"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, nil, "", err
	}
	idSeen := map[string]bool{}
	goneSeen := map[string]bool{}
	for _, h := range doc.History {
		for _, m := range h.MessagesAdded {
			id := m.Message.ThreadID
			if id != "" && !idSeen[id] {
				idSeen[id] = true
				ids = append(ids, id)
			}
		}
		for _, m := range h.LabelsAdded {
			id := m.Message.ThreadID
			if id != "" && !idSeen[id] {
				idSeen[id] = true
				ids = append(ids, id)
			}
		}
		for _, m := range h.LabelsRemoved {
			id := m.Message.ThreadID
			if id != "" && !idSeen[id] {
				idSeen[id] = true
				ids = append(ids, id)
			}
		}
		for _, m := range h.MessagesDeleted {
			id := m.Message.ThreadID
			if id != "" && !goneSeen[id] {
				goneSeen[id] = true
				gone = append(gone, id)
			}
		}
	}
	latest = doc.HistoryID
	if latest == "" {
		latest = start
	}
	return ids, gone, latest, nil
}

func hasLabel(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
