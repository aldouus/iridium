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
	ID      string    `json:"id"`
	Sender  string    `json:"sender"`
	To      string    `json:"to"`
	Cc      string    `json:"cc"`
	Subject string    `json:"subject"`
	Snippet string    `json:"snippet"`
	Body    string    `json:"body"`
	Unread  bool      `json:"unread"`
	Starred bool      `json:"starred"`
	Split   Split     `json:"split"`
	Done    bool      `json:"done"`
	Muted   bool      `json:"muted"`
	Trash   bool      `json:"trash"`
	Spam    bool      `json:"spam"`
	Draft   bool      `json:"draft"`
	SentBox bool      `json:"sent"`
	Remind  time.Time `json:"remind,omitempty"`
}

type SendReq struct {
	ThreadID string `json:"thread_id"`
	To       string `json:"to"`
	Cc       string `json:"cc"`
	Subject  string `json:"subject"`
	Body     string `json:"body"`
	ReplyAll bool   `json:"reply_all"`
	AndDone  bool   `json:"and_done"`
}

type Store interface {
	List(ctx context.Context, split Split) ([]Thread, error)
	Get(ctx context.Context, id string) (Thread, error)
	Modify(ctx context.Context, id string, act Action) error
	Send(ctx context.Context, req SendReq) error
	Undo(ctx context.Context) error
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
