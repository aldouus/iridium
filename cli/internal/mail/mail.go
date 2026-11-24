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
	Calendar  Split = "calendar"
	Chat      Split = "chat"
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

	// Last message, used when replying. Empty Last* falls back to Sender/To/Cc.
	LastFrom   string
	LastTo     string
	LastCc     string
	ReplyTo    string
	MessageID  string
	References string

	Attachments   []Attachment
	Labels        []string
	ReminderID    string
	LastAPIID     string
	ListUnsub     string
	ListUnsubPost string
}

// Attachment is a MIME part. Inline images are placed in the HTML body.
// MsgID and APIID are Gmail ids used to fetch bytes that were not inlined.
type Attachment struct {
	Filename string
	Mime     string
	Data     []byte
	CID      string
	Inline   bool
	MsgID    string
	APIID    string
	Size     int
}

type SendReq struct {
	ThreadID    string
	From        string
	To          string
	Cc          string
	Bcc         string
	Subject     string
	Body        string
	ReplyAll    bool
	AndDone     bool
	Forward     bool
	Draft       bool
	InReplyTo   string
	References  string
	Attachments []Attachment
	PixelURL    string
	Links       map[string]string
}

// Accounter is implemented by stores that know the signed-in mailbox.
type Accounter interface {
	Account(ctx context.Context) (email string, aliases []Alias, err error)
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
	return Reply(nil, t, replyAll)
}
