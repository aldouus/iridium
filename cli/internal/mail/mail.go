package mail

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

type Split string

const (
	Important Split = "important"
	Other     Split = "other"
	Starred   Split = "starred"
	Drafts    Split = "drafts"
	Sent      Split = "sent"
	Done      Split = "done"
	Reminders Split = "reminders"
	Muted     Split = "muted"
	SpamBox   Split = "spam"
	TrashBox  Split = "trash"
	All       Split = "all"
)

type Thread struct {
	ID      string
	Sender  string
	To      string
	Cc      string
	Subject string
	Snippet string
	Body    string
	Unread  bool
	Starred bool
	Split   Split
	Done    bool
	Muted   bool
	Trash   bool
	Spam    bool
	Draft   bool
	SentBox bool
	Remind  time.Time
}

type SendReq struct {
	ThreadID string
	To       string
	Cc       string
	Subject  string
	Body     string
	ReplyAll bool
	AndDone  bool
}

type ListReq struct {
	Split      Split
	Query      string
	PageToken  string
	MaxResults int
}

func (r ListReq) limit(def int) int {
	if r.MaxResults > 0 {
		return r.MaxResults
	}
	return def
}

func (r ListReq) combinedQuery(splitQ string) string {
	extra := strings.TrimSpace(r.Query)
	switch {
	case extra == "":
		return splitQ
	case splitQ == "":
		return extra
	default:
		return "(" + splitQ + ") (" + extra + ")"
	}
}

type ListPage struct {
	Threads       []Thread
	NextPageToken string
}

type Store interface {
	List(ctx context.Context, req ListReq) (ListPage, error)
	Get(ctx context.Context, id string) (Thread, error)
	Modify(ctx context.Context, id string, act Action) error
	Send(ctx context.Context, req SendReq) error
	Undo(ctx context.Context) error
}

type queryToken struct {
	field string
	text  string
}

type queryTokens []queryToken

func parseQuery(q string) queryTokens {
	r := []rune(strings.TrimSpace(q))
	var out queryTokens
	i := 0
	for i < len(r) {
		for i < len(r) && (r[i] == ' ' || r[i] == '\t' || r[i] == '\n') {
			i++
		}
		if i >= len(r) {
			break
		}
		field, n := queryFieldAt(r[i:])
		i += n
		if i >= len(r) {
			break
		}
		var text string
		if r[i] == '"' {
			i++
			start := i
			for i < len(r) && r[i] != '"' {
				i++
			}
			text = string(r[start:i])
			if i < len(r) {
				i++
			}
		} else {
			start := i
			for i < len(r) && r[i] != ' ' && r[i] != '\t' && r[i] != '\n' {
				i++
			}
			text = string(r[start:i])
		}
		text = strings.ToLower(strings.TrimSpace(text))
		if text == "" {
			continue
		}
		out = append(out, queryToken{field: field, text: text})
	}
	return out
}

func queryFieldAt(r []rune) (string, int) {
	s := strings.ToLower(string(r))
	for _, name := range []string{"from", "subject"} {
		p := name + ":"
		if strings.HasPrefix(s, p) {
			return name, len([]rune(p))
		}
	}
	return "", 0
}

func (tok queryToken) match(t Thread) bool {
	switch tok.field {
	case "from":
		return strings.Contains(strings.ToLower(t.Sender), tok.text)
	case "subject":
		return strings.Contains(strings.ToLower(t.Subject), tok.text)
	default:
		blob := strings.ToLower(t.Sender + " " + t.Subject + " " + t.Snippet + " " + t.Body)
		return strings.Contains(blob, tok.text)
	}
}

func (toks queryTokens) match(t Thread) bool {
	for _, tok := range toks {
		if !tok.match(t) {
			return false
		}
	}
	return true
}

func (t Thread) matchesQuery(q string) bool {
	toks := parseQuery(q)
	if len(toks) == 0 {
		return true
	}
	return toks.match(t)
}

type Action string

const (
	ActDone        Action = "done"
	ActUndone      Action = "undone"
	ActStar        Action = "star"
	ActUnstar      Action = "unstar"
	ActRead        Action = "read"
	ActUnread      Action = "unread"
	ActTrash       Action = "trash"
	ActSpam        Action = "spam"
	ActMute        Action = "mute"
	ActRemind      Action = "remind"
	ActUnsub       Action = "unsubscribe"
	ActLabel       Action = "label"
	ActRemoveLabel Action = "remove-label"
	ActMove        Action = "move"
)

func Truncate(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if n <= 0 {
		return s
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	runes := []rune(s)
	if n < 2 {
		return string(runes[:n])
	}
	return string(runes[:n-1]) + "…"
}

func Recipients(t Thread, replyAll bool) (to, cc string) {
	if !replyAll {
		return t.Sender, ""
	}
	to = t.Sender
	if t.To != "" {
		if to != "" {
			to += ", "
		}
		to += t.To
	}
	return to, t.Cc
}
