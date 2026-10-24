package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

type undoOp struct {
	id     string
	add    []string
	remove []string
	trash  bool
}

func (o undoOp) apply(g *Gmail, ctx context.Context, undo bool) error {
	if o.trash {
		path := "/trash"
		if undo {
			path = "/untrash"
		}
		return g.post(ctx, g.usersMe()+"/threads/"+url.PathEscape(o.id)+path, nil)
	}
	add, remove := o.add, o.remove
	if undo {
		add, remove = o.remove, o.add
	}
	return g.applyLabels(ctx, o.id, add, remove)
}

type undoFrame struct {
	ops []undoOp
}

type persistSource struct {
	g    *Gmail
	base oauth2.TokenSource
}

func (p *persistSource) Token() (*oauth2.Token, error) {
	tok, err := p.base.Token()
	if err != nil {
		return nil, classifyRefresh(err)
	}
	p.g.mu.Lock()
	defer p.g.mu.Unlock()
	if p.g.closed {
		return nil, errClosed
	}
	out := p.g.saved.withOAuth2(tok)
	if out.AccessToken != p.g.saved.AccessToken || !out.Expiry.Equal(p.g.saved.Expiry) {
		if err := SaveToken(out); err != nil {
			return nil, err
		}
		p.g.saved = out
		p.g.Token = out.AccessToken
	}
	return tok, nil
}

type Gmail struct {
	mu     sync.Mutex
	closed bool
	Token  string
	HTTP   *http.Client
	Base   string
	splitQ map[Split]string
	undos  []undoFrame
	oauth  *OAuth
	saved  Token
	src    oauth2.TokenSource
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

func (g *Gmail) Get(ctx context.Context, id string) (Thread, error) {
	raw, err := g.get(ctx, g.usersMe()+"/threads/"+url.PathEscape(id)+"?format=full")
	if err != nil {
		return Thread{}, err
	}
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

func (g *Gmail) Attach(o OAuth, t Token) {
	g.mu.Lock()
	defer g.mu.Unlock()
	cp := o
	g.oauth = &cp
	g.saved = t
	g.Token = t.AccessToken
	g.closed = false
	otok := &oauth2.Token{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken, Expiry: t.Expiry}
	inner := o.config("").TokenSource(context.Background(), otok)
	g.src = oauth2.ReuseTokenSource(otok, &persistSource{g: g, base: inner})
}

func (g *Gmail) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	g.Token = ""
	g.saved = Token{}
	g.oauth = nil
	g.src = nil
}

func (g *Gmail) labelsFor(act Action, th Thread) (op undoOp, ok bool, err error) {
	op.id = th.ID
	switch act {
	case ActDone:
		op.remove = []string{"INBOX"}
		if th.Unread {
			op.remove = append(op.remove, "UNREAD")
		}
		return op, true, nil
	case ActUndone:
		op.add = []string{"INBOX"}
		return op, true, nil
	case ActStar:
		if th.Starred {
			op.remove = []string{"STARRED"}
		} else {
			op.add = []string{"STARRED"}
		}
		return op, true, nil
	case ActUnstar:
		op.remove = []string{"STARRED"}
		return op, true, nil
	case ActRead:
		op.remove = []string{"UNREAD"}
		return op, true, nil
	case ActUnread:
		op.add = []string{"UNREAD"}
		return op, true, nil
	case ActTrash:
		op.trash = true
		return op, true, nil
	case ActSpam:
		op.add = []string{"SPAM"}
		op.remove = []string{"INBOX"}
		return op, true, nil
	case ActMute:
		return undoOp{}, false, fmt.Errorf("gmail cannot mute")
	default:
		return undoOp{}, false, nil
	}
}

func (g *Gmail) usersMe() string {
	if g.Base != "" {
		return strings.TrimRight(g.Base, "/") + "/users/me"
	}
	return "https://gmail.googleapis.com/gmail/v1/users/me"
}

func (g *Gmail) bearer(_ context.Context) (string, error) {
	g.mu.Lock()
	if g.closed {
		g.mu.Unlock()
		return "", errClosed
	}
	src := g.src
	saved := g.saved
	token := g.Token
	g.mu.Unlock()

	if src != nil {
		tok, err := src.Token()
		if err != nil {
			g.mu.Lock()
			if !g.closed && g.saved.AccessToken != "" && g.saved.AccessToken != saved.AccessToken && !g.saved.expired() {
				t := g.Token
				g.mu.Unlock()
				return t, nil
			}
			g.mu.Unlock()
			return "", err
		}
		return tok.AccessToken, nil
	}
	if token == "" {
		return "", ErrNeedSignIn
	}
	return token, nil
}

func (g *Gmail) forceRefresh(ctx context.Context) error {
	g.mu.Lock()
	if g.closed || g.oauth == nil || g.saved.RefreshToken == "" {
		closed := g.closed
		g.mu.Unlock()
		if closed {
			return errClosed
		}
		return ErrNeedSignIn
	}
	saved := g.saved
	o := *g.oauth
	g.mu.Unlock()

	t, err := o.refresh(ctx, saved, func() error {
		g.mu.Lock()
		defer g.mu.Unlock()
		if g.closed {
			return errClosed
		}
		return nil
	})
	if err != nil {
		g.mu.Lock()
		if !g.closed && g.saved.AccessToken != saved.AccessToken && !g.saved.expired() {
			g.mu.Unlock()
			return nil
		}
		g.mu.Unlock()
		return err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return errClosed
	}
	g.saved = t
	g.Token = t.AccessToken
	otok := &oauth2.Token{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken, Expiry: t.Expiry}
	inner := g.oauth.config("").TokenSource(context.Background(), otok)
	g.src = oauth2.ReuseTokenSource(otok, &persistSource{g: g, base: inner})
	return nil
}

func (g *Gmail) doAuthReq(ctx context.Context, build func() (*http.Request, error)) (*http.Response, error) {
	do := func() (*http.Response, error) {
		req, err := build()
		if err != nil {
			return nil, err
		}
		token, err := g.bearer(ctx)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		return g.HTTP.Do(req)
	}
	res, err := do()
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusUnauthorized {
		return res, nil
	}
	res.Body.Close()
	if err := g.forceRefresh(ctx); err != nil {
		return nil, err
	}
	return do()
}

func (g *Gmail) post(ctx context.Context, rawURL string, body []byte) error {
	res, err := g.doAuthReq(ctx, func() (*http.Request, error) {
		var rdr io.Reader
		if len(body) > 0 {
			rdr = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, rdr)
		if err != nil {
			return nil, err
		}
		if len(body) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, nil
	})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("gmail: %s", res.Status)
	}
	return nil
}

func (g *Gmail) applyLabels(ctx context.Context, id string, add, remove []string) error {
	payload := map[string]any{}
	if len(add) > 0 {
		payload["addLabelIds"] = add
	}
	if len(remove) > 0 {
		payload["removeLabelIds"] = remove
	}
	body, _ := json.Marshal(payload)
	return g.post(ctx, g.usersMe()+"/threads/"+url.PathEscape(id)+"/modify", body)
}

func (g *Gmail) Modify(ctx context.Context, id string, act Action) error {
	return g.ModifyAll(ctx, []string{id}, act)
}

func (g *Gmail) ModifyAll(ctx context.Context, ids []string, act Action) error {
	if act == ActMute {
		return fmt.Errorf("gmail cannot mute")
	}
	var ops []undoOp
	for _, id := range ids {
		th, err := g.Get(ctx, id)
		if err != nil {
			th = Thread{ID: id}
		} else {
			th.ID = id
		}
		op, ok, err := g.labelsFor(act, th)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		op.id = id
		if err := op.apply(g, ctx, false); err != nil {
			return err
		}
		ops = append(ops, op)
	}
	if len(ops) == 0 {
		return nil
	}
	g.mu.Lock()
	g.undos = append(g.undos, undoFrame{ops: ops})
	g.mu.Unlock()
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
	if err := g.post(ctx, g.usersMe()+"/messages/send", body); err != nil {
		return err
	}
	if req.AndDone && req.ThreadID != "" {
		return g.Modify(ctx, req.ThreadID, ActDone)
	}
	return nil
}

func (g *Gmail) Undo(ctx context.Context) error {
	g.mu.Lock()
	if len(g.undos) == 0 {
		g.mu.Unlock()
		return ErrNothingToUndo
	}
	frame := g.undos[len(g.undos)-1]
	g.undos = g.undos[:len(g.undos)-1]
	g.mu.Unlock()
	for i := len(frame.ops) - 1; i >= 0; i-- {
		if err := frame.ops[i].apply(g, ctx, true); err != nil {
			g.mu.Lock()
			g.undos = append(g.undos, frame)
			g.mu.Unlock()
			return err
		}
	}
	return nil
}

func (g *Gmail) get(ctx context.Context, rawURL string) ([]byte, error) {
	res, err := g.doAuthReq(ctx, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	})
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
