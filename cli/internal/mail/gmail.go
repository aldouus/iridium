package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Gmail struct {
	Token   string
	HTTP    *http.Client
	BaseURL string
	Sleep   func(time.Duration)
	splitQ  map[Split]string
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

func (g *Gmail) endpoint(path string) string {
	base := strings.TrimRight(g.BaseURL, "/")
	if base == "" {
		base = "https://gmail.googleapis.com"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return base + path
}

func (g *Gmail) List(ctx context.Context, req ListReq) (ListPage, error) {
	vals := url.Values{
		"q":          {req.combinedQuery(g.splitQ[req.Split])},
		"maxResults": {strconv.Itoa(req.limit(50))},
	}
	if req.PageToken != "" {
		vals.Set("pageToken", req.PageToken)
	}
	raw, err := g.get(ctx, g.endpoint("/gmail/v1/users/me/threads?"+vals.Encode()))
	if err != nil {
		return ListPage{}, err
	}
	var list struct {
		Threads []struct {
			ID      string `json:"id"`
			Snippet string `json:"snippet"`
		} `json:"threads"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return ListPage{}, err
	}
	ids := make([]string, 0, len(list.Threads))
	snips := make(map[string]string, len(list.Threads))
	for _, t := range list.Threads {
		ids = append(ids, t.ID)
		snips[t.ID] = t.Snippet
	}
	threads, err := g.threadsMeta(ctx, ids, req.Split, snips)
	if err != nil {
		return ListPage{}, err
	}
	return ListPage{Threads: threads, NextPageToken: list.NextPageToken}, nil
}

const batchSize = 50

type batchReply struct {
	status int
	body   []byte
}

func (r batchReply) ok() bool {
	return r.status >= 200 && r.status < 300
}

func (r batchReply) retryable() bool {
	return r.status == http.StatusTooManyRequests
}

func (r batchReply) hardFail() bool {
	return r.status == http.StatusTooManyRequests || r.status >= 500
}

func (g *Gmail) waitBackoff(attempt int) {
	d := time.Duration(100*(1<<attempt)) * time.Millisecond
	if g.Sleep != nil {
		g.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (g *Gmail) threadsMeta(ctx context.Context, ids []string, split Split, snips map[string]string) ([]Thread, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	paths := g.metaPaths(ids)
	replies, err := g.batchGET(ctx, paths)
	if err != nil {
		return nil, err
	}
	for attempt := 0; attempt < 3; attempt++ {
		var retryIdx []int
		var retryPaths []string
		for i, r := range replies {
			if r.retryable() {
				retryIdx = append(retryIdx, i)
				retryPaths = append(retryPaths, paths[i])
			}
		}
		if len(retryIdx) == 0 {
			break
		}
		g.waitBackoff(attempt)
		next, err := g.batchGET(ctx, retryPaths)
		if err != nil {
			return nil, err
		}
		for j, idx := range retryIdx {
			if j < len(next) {
				replies[idx] = next[j]
			}
		}
	}
	for _, r := range replies {
		if r.hardFail() {
			return nil, fmt.Errorf("gmail batch: %d", r.status)
		}
	}
	out := make([]Thread, 0, len(ids))
	for i, id := range ids {
		th := Thread{ID: id, Snippet: snips[id], Split: split}
		if i < len(replies) && replies[i].ok() && len(replies[i].body) > 0 {
			var p gmailThread
			if json.Unmarshal(replies[i].body, &p) == nil {
				parsed := p.asThread(split, false)
				if parsed.ID == "" {
					parsed.ID = id
				}
				if parsed.Snippet == "" {
					parsed.Snippet = snips[id]
				}
				th = parsed
			}
		}
		if th.ID == "" {
			th.ID = id
		}
		out = append(out, th)
	}
	return out, nil
}

func (g *Gmail) metaPaths(ids []string) []string {
	q := url.Values{
		"format":          {"metadata"},
		"metadataHeaders": {"From", "To", "Cc", "Subject"},
	}.Encode()
	paths := make([]string, len(ids))
	for i, id := range ids {
		paths[i] = "/gmail/v1/users/me/threads/" + url.PathEscape(id) + "?" + q
	}
	return paths
}

func (g *Gmail) batchGET(ctx context.Context, paths []string) ([]batchReply, error) {
	out := make([]batchReply, len(paths))
	for i := 0; i < len(paths); i += batchSize {
		end := min(i+batchSize, len(paths))
		chunk, err := g.batchChunk(ctx, paths[i:end])
		if err != nil {
			return nil, err
		}
		copy(out[i:end], chunk)
	}
	return out, nil
}

func (g *Gmail) batchChunk(ctx context.Context, paths []string) ([]batchReply, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for i, path := range paths {
		h := make(textproto.MIMEHeader)
		h.Set("Content-Type", "application/http")
		h.Set("Content-ID", fmt.Sprintf("<%d>", i))
		part, err := w.CreatePart(h)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(part, "GET %s\r\n\r\n", path)
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint("/batch/gmail/v1"), &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Content-Type", "multipart/mixed; boundary="+w.Boundary())
	res, err := g.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return nil, fmt.Errorf("gmail batch: %s", res.Status)
	}
	_, params, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if err != nil {
		return nil, err
	}
	mr := multipart.NewReader(res.Body, params["boundary"])
	byID := map[int]batchReply{}
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		raw, _ := io.ReadAll(io.LimitReader(p, 2<<20))
		idx, ok := contentID(p.Header.Get("Content-ID")).index()
		if !ok {
			continue
		}
		part := rawHTTP(raw)
		byID[idx] = batchReply{status: part.status(), body: part.jsonBody()}
	}
	out := make([]batchReply, len(paths))
	for i := range paths {
		out[i] = byID[i]
	}
	return out, nil
}

type contentID string

func (id contentID) index() (int, bool) {
	s := strings.Trim(string(id), "<> \t\"")
	s = strings.TrimPrefix(s, "response-")
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

type rawHTTP []byte

func (p rawHTTP) status() int {
	line, _, _ := strings.Cut(string(p), "\n")
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0
	}
	n, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0
	}
	return n
}

func (p rawHTTP) jsonBody() []byte {
	s := string(p)
	if i := strings.Index(s, "\r\n\r\n"); i >= 0 {
		return []byte(s[i+4:])
	}
	if i := strings.Index(s, "\n\n"); i >= 0 {
		return []byte(s[i+2:])
	}
	return []byte(s)
}

func (g *Gmail) Get(ctx context.Context, id string) (Thread, error) {
	raw, err := g.get(ctx, g.endpoint("/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?format=full"))
	if err != nil {
		return Thread{}, err
	}
	var p gmailThread
	if err := json.Unmarshal(raw, &p); err != nil {
		return Thread{}, err
	}
	if p.ID == "" {
		p.ID = id
	}
	return p.asThread("", true), nil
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint("/gmail/v1/users/me/threads/"+url.PathEscape(id)+"/modify"), strings.NewReader(string(body)))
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
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.endpoint("/gmail/v1/users/me/messages/send"), strings.NewReader(string(body)))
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

type gmailHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type gmailPart struct {
	MimeType string `json:"mimeType"`
	Body     struct {
		Data string `json:"data"`
	} `json:"body"`
}

type gmailMessage struct {
	Snippet  string       `json:"snippet"`
	LabelIDs []string     `json:"labelIds"`
	Payload  gmailPayload `json:"payload"`
}

type gmailPayload struct {
	Headers []gmailHeader `json:"headers"`
	Body    struct {
		Data string `json:"data"`
	} `json:"body"`
	Parts []gmailPart `json:"parts"`
}

type gmailThread struct {
	ID       string         `json:"id"`
	Messages []gmailMessage `json:"messages"`
}

func (m gmailMessage) header(name string) string {
	for _, h := range m.Payload.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

func (p gmailThread) asThread(split Split, withBody bool) Thread {
	if len(p.Messages) == 0 {
		return Thread{ID: p.ID, Split: split}
	}
	first := p.Messages[0]
	last := p.Messages[len(p.Messages)-1]
	th := Thread{
		ID:      p.ID,
		Sender:  first.header("From"),
		To:      first.header("To"),
		Cc:      first.header("Cc"),
		Subject: first.header("Subject"),
		Snippet: first.Snippet,
		Unread:  hasLabel(first.LabelIDs, "UNREAD"),
		Starred: hasLabel(first.LabelIDs, "STARRED"),
		Split:   split,
	}
	if !withBody {
		return th
	}
	var b strings.Builder
	for _, m := range p.Messages {
		fmt.Fprintf(&b, "%s\n%s\n\n%s\n\n", m.header("From"), m.header("Date"), messageText(m.Payload.Body.Data, m.Payload.Parts))
	}
	th.Body = strings.TrimSpace(b.String())
	if th.Body == "" {
		th.Body = last.Snippet
	}
	return th
}

func hasLabel(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}

func messageText(body string, parts []gmailPart) string {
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
