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
	"sync"
	"time"
)

type Gmail struct {
	Token  string
	HTTP   *http.Client
	splitQ map[Split]string
	snooze *SnoozeFile
	mu     sync.Mutex
	me     *Profile
	labels map[string]string
}

func NewGmail(token string) *Gmail {
	return &Gmail{
		Token:  token,
		HTTP:   &http.Client{Timeout: 20 * time.Second},
		snooze: NewSnoozeFile(""),
		me:     NewProfile(""),
		labels: map[string]string{},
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

func (g *Gmail) Owner() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.me != nil {
		return g.me.Email
	}
	return ""
}

func (g *Gmail) List(ctx context.Context, split Split) ([]Thread, error) {
	if err := g.wakeDue(ctx); err != nil {
		return nil, err
	}
	_ = g.ensureProfile(ctx)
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
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?format=full")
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
		ID:            payload.ID,
		Sender:        header(last.Payload.Headers, "From"),
		To:            header(last.Payload.Headers, "To"),
		Cc:            header(last.Payload.Headers, "Cc"),
		Subject:       header(last.Payload.Headers, "Subject"),
		Snippet:       first.Snippet,
		Unread:        hasLabel(first.LabelIDs, "UNREAD"),
		Starred:       hasLabel(first.LabelIDs, "STARRED"),
		MessageID:     header(last.Payload.Headers, "Message-ID"),
		References:    header(last.Payload.Headers, "References"),
		ReplyToHeader: header(last.Payload.Headers, "Reply-To"),
		ListUnsub:     header(last.Payload.Headers, "List-Unsubscribe"),
		ListUnsubPost: header(last.Payload.Headers, "List-Unsubscribe-Post"),
	}
	if th.Subject == "" {
		th.Subject = header(first.Payload.Headers, "Subject")
	}
	if th.ListUnsub == "" {
		th.ListUnsub = header(first.Payload.Headers, "List-Unsubscribe")
		th.ListUnsubPost = header(first.Payload.Headers, "List-Unsubscribe-Post")
	}
	var lids []string
	for _, msg := range payload.Messages {
		lids = append(lids, msg.LabelIDs...)
	}
	th.Labels = g.userLabelNames(ctx, lids)
	if g.snooze != nil {
		at, ok, err := g.snooze.Until(id)
		if err != nil {
			return Thread{}, err
		}
		if ok {
			th.Remind = at
		}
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

func (g *Gmail) Modify(ctx context.Context, id string, act Action) error {
	add, remove := []string{}, []string{}
	switch act.Kind() {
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
	case ActLabel:
		return g.labelThread(ctx, id, act.Arg())
	case ActMove:
		return g.moveThread(ctx, id, act.Arg())
	case ActRemoveLabel:
		return g.removeThreadLabels(ctx, id, act.Arg())
	case ActUnsub:
		return g.unsubscribe(ctx, id, act)
	case ActRemind:
		return g.remindThread(ctx, id, act.Arg())
	default:
		return nil
	}
	return g.postModify(ctx, id, add, remove)
}

func (g *Gmail) postModify(ctx context.Context, id string, add, remove []string) error {
	if len(add) == 0 && len(remove) == 0 {
		return nil
	}
	body, err := json.Marshal(map[string]any{"addLabelIds": add, "removeLabelIds": remove})
	if err != nil {
		return err
	}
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

func (g *Gmail) labelThread(ctx context.Context, id, name string) error {
	if d := LookupDest(name); d.Kind != DestLabel {
		return fmt.Errorf("reserved name")
	}
	lid, err := g.resolveLabel(ctx, name)
	if err != nil {
		return err
	}
	return g.postModify(ctx, id, []string{lid}, nil)
}

func (g *Gmail) moveThread(ctx context.Context, id, name string) error {
	d := LookupDest(name)
	switch d.Kind {
	case DestReject, DestRemind:
		return fmt.Errorf("%s", d.Error())
	case DestStar:
		return g.postModify(ctx, id, []string{"STARRED"}, nil)
	case DestSplit:
		return g.moveSplit(ctx, id, d.Split)
	default:
		lid, err := g.resolveLabel(ctx, d.Name)
		if err != nil {
			return err
		}
		return g.postModify(ctx, id, []string{lid}, []string{"INBOX"})
	}
}

func (g *Gmail) moveSplit(ctx context.Context, id string, sp Split) error {
	switch sp {
	case Other:
		return g.postModify(ctx, id, []string{"INBOX", "CATEGORY_PROMOTIONS"}, []string{"IMPORTANT", "TRASH", "SPAM"})
	case Important:
		return g.postModify(ctx, id, []string{"INBOX", "IMPORTANT"}, []string{"CATEGORY_PROMOTIONS", "CATEGORY_SOCIAL", "CATEGORY_UPDATES", "CATEGORY_FORUMS"})
	case Done:
		return g.postModify(ctx, id, nil, []string{"INBOX", "UNREAD"})
	case TrashBox:
		return g.postModify(ctx, id, []string{"TRASH"}, []string{"INBOX"})
	case SpamBox:
		return g.postModify(ctx, id, []string{"SPAM"}, []string{"INBOX"})
	case Drafts:
		return g.postModify(ctx, id, []string{"DRAFT"}, nil)
	case Sent:
		return g.postModify(ctx, id, []string{"SENT"}, nil)
	default:
		return fmt.Errorf("cannot move to %s", sp)
	}
}

func (g *Gmail) removeThreadLabels(ctx context.Context, id, name string) error {
	ids, err := g.threadUserLabels(ctx, id)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return fmt.Errorf("no labels")
	}
	switch {
	case name == "*":
		return g.postModify(ctx, id, nil, ids)
	case name == "":
		return g.postModify(ctx, id, nil, []string{ids[len(ids)-1]})
	default:
		lid, err := g.findLabel(ctx, name)
		if err != nil {
			return err
		}
		return g.postModify(ctx, id, nil, []string{lid})
	}
}

func (g *Gmail) remindThread(ctx context.Context, id, when string) error {
	at, err := time.Parse(time.RFC3339, when)
	if err != nil {
		return fmt.Errorf("bad remind time")
	}
	snoozed, err := g.resolveLabel(ctx, "snoozed")
	if err != nil {
		return err
	}
	if g.snooze != nil {
		if err := g.snooze.Set(id, at); err != nil {
			return err
		}
	}
	return g.postModify(ctx, id, []string{snoozed}, []string{"INBOX"})
}

func (g *Gmail) unsubscribe(ctx context.Context, id string, act Action) error {
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?format=metadata&metadataHeaders=List-Unsubscribe&metadataHeaders=List-Unsubscribe-Post")
	if err != nil {
		return err
	}
	var payload struct {
		Messages []struct {
			Payload struct {
				Headers []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"headers"`
			} `json:"payload"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	if len(payload.Messages) == 0 {
		return fmt.Errorf("no unsubscribe")
	}
	last := payload.Messages[len(payload.Messages)-1]
	first := payload.Messages[0]
	listUnsub := header(last.Payload.Headers, "List-Unsubscribe")
	listPost := header(last.Payload.Headers, "List-Unsubscribe-Post")
	if listUnsub == "" {
		listUnsub = header(first.Payload.Headers, "List-Unsubscribe")
		listPost = header(first.Payload.Headers, "List-Unsubscribe-Post")
	}
	live := ParseUnsub(listUnsub, listPost)
	if !live.OffersPOST() {
		return fmt.Errorf("no unsubscribe")
	}
	shown := strings.TrimSpace(act.Arg())
	if shown == "" {
		shown = live.HTTP
	}
	if !live.sameHost(Unsub{HTTP: shown, Post: live.Post}.Host()) {
		return fmt.Errorf("unsubscribe: host changed")
	}
	post := Unsub{HTTP: shown, Post: live.Post}
	if !post.OffersPOST() {
		return fmt.Errorf("no unsubscribe")
	}
	if err := post.POST(ctx); err != nil {
		return err
	}
	return g.postModify(ctx, id, nil, []string{"INBOX", "UNREAD"})
}

func (g *Gmail) resolveLabel(ctx context.Context, name string) (string, error) {
	id, err := g.findLabel(ctx, name)
	if err == nil {
		return id, nil
	}
	return g.createLabel(ctx, name)
}

func (g *Gmail) findLabel(ctx context.Context, name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("need a label")
	}
	if id, ok := systemLabelID(name); ok {
		return id, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.ensureLabelsLocked(ctx); err != nil {
		return "", err
	}
	for id, n := range g.labels {
		if strings.EqualFold(n, name) || id == name {
			return id, nil
		}
	}
	return "", fmt.Errorf("no labels")
}

func (g *Gmail) createLabel(ctx context.Context, name string) (string, error) {
	body, err := json.Marshal(map[string]string{"name": name})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://gmail.googleapis.com/gmail/v1/users/me/labels", strings.NewReader(string(body)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Content-Type", "application/json")
	res, err := g.HTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("gmail label: %s", res.Status)
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &created); err != nil {
		return "", err
	}
	if created.ID == "" {
		return "", fmt.Errorf("gmail label: empty id")
	}
	g.mu.Lock()
	if g.labels == nil {
		g.labels = map[string]string{}
	}
	g.labels[created.ID] = name
	g.mu.Unlock()
	return created.ID, nil
}

func (g *Gmail) threadUserLabels(ctx context.Context, id string) ([]string, error) {
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/threads/"+url.PathEscape(id)+"?format=minimal")
	if err != nil {
		return nil, err
	}
	var payload struct {
		Messages []struct {
			LabelIDs []string `json:"labelIds"`
		} `json:"messages"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, msg := range payload.Messages {
		for _, lid := range msg.LabelIDs {
			if systemLabel[lid] || seen[lid] {
				continue
			}
			seen[lid] = true
			out = append(out, lid)
		}
	}
	return out, nil
}

func systemLabelID(name string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "inbox":
		return "INBOX", true
	case "starred":
		return "STARRED", true
	case "important":
		return "IMPORTANT", true
	case "unread":
		return "UNREAD", true
	case "trash":
		return "TRASH", true
	case "spam":
		return "SPAM", true
	case "sent":
		return "SENT", true
	case "draft", "drafts":
		return "DRAFT", true
	case "other":
		return "CATEGORY_PROMOTIONS", true
	default:
		return "", false
	}
}

var systemLabel = map[string]bool{
	"INBOX": true, "UNREAD": true, "STARRED": true, "IMPORTANT": true,
	"TRASH": true, "SPAM": true, "SENT": true, "DRAFT": true,
	"CATEGORY_PERSONAL": true, "CATEGORY_SOCIAL": true,
	"CATEGORY_PROMOTIONS": true, "CATEGORY_UPDATES": true, "CATEGORY_FORUMS": true,
	"CHAT": true,
}

func (g *Gmail) Send(ctx context.Context, req SendReq) error {
	raw822, err := req.RFC822()
	if err != nil {
		return err
	}
	payload := map[string]any{"raw": base64.URLEncoding.EncodeToString([]byte(raw822))}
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

func (g *Gmail) wakeDue(ctx context.Context) error {
	if g.snooze == nil {
		return nil
	}
	now := time.Now()
	due, err := g.snooze.Due(now)
	if err != nil {
		return err
	}
	pending, err := g.snooze.Pending(now)
	if err != nil {
		return err
	}
	if len(due) == 0 && len(pending) == 0 {
		return nil
	}
	snoozed, err := g.resolveLabel(ctx, "snoozed")
	if err != nil {
		return err
	}
	for _, item := range due {
		if err := g.postModify(ctx, item.ID, []string{"INBOX"}, []string{snoozed}); err != nil {
			continue
		}
		_ = g.snooze.ClearIf(item.ID, item.At)
	}
	for _, item := range pending {
		_ = g.postModify(ctx, item.ID, []string{snoozed}, []string{"INBOX"})
	}
	return nil
}

func (g *Gmail) ensureProfile(ctx context.Context) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.me != nil && g.me.Email != "" {
		return nil
	}
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/profile")
	if err != nil {
		return err
	}
	var p struct {
		EmailAddress string `json:"emailAddress"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return err
	}
	if g.me == nil {
		g.me = NewProfile("")
	}
	return g.me.SetEmail(p.EmailAddress)
}

func (g *Gmail) ensureLabelsLocked(ctx context.Context) error {
	if len(g.labels) > 0 {
		return nil
	}
	raw, err := g.get(ctx, "https://gmail.googleapis.com/gmail/v1/users/me/labels")
	if err != nil {
		return err
	}
	var payload struct {
		Labels []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"labels"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return err
	}
	g.labels = map[string]string{}
	for _, l := range payload.Labels {
		g.labels[l.ID] = l.Name
	}
	return nil
}

func (g *Gmail) userLabelNames(ctx context.Context, ids []string) []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	_ = g.ensureLabelsLocked(ctx)
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		if systemLabel[id] || seen[id] {
			continue
		}
		seen[id] = true
		if name := g.labels[id]; name != "" {
			out = append(out, name)
		}
	}
	return out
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
