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
		return splitQ + " " + extra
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

func (t Thread) matchesQuery(q string) bool {
	q = strings.ToLower(strings.TrimSpace(q))
	if q == "" {
		return true
	}
	blob := strings.ToLower(t.Sender + " " + t.Subject + " " + t.Snippet + " " + t.Body)
	return strings.Contains(blob, q)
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
