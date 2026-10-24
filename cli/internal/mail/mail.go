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
	ID        string
	Sender    string
	To        string
	Cc        string
	Subject   string
	Snippet   string
	Body      string
	Unread    bool
	Starred   bool
	Split     Split
	Done      bool
	Muted     bool
	Trash     bool
	Spam      bool
	Draft     bool
	SentBox   bool
	Remind    time.Time
	Labels    []string
	ListUnsub string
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

func (a Action) Kind() Action {
	k, _, _ := strings.Cut(string(a), ":")
	return Action(k)
}

func (a Action) Arg() string {
	_, arg, ok := strings.Cut(string(a), ":")
	if !ok {
		return ""
	}
	return arg
}

func (a Action) WithArg(s string) Action {
	if s == "" {
		return a.Kind()
	}
	return Action(string(a.Kind()) + ":" + s)
}

func (a Action) Status() string {
	switch a.Kind() {
	case ActRemind:
		if t, err := time.Parse(time.RFC3339, a.Arg()); err == nil {
			return "remind " + t.Local().Format("Mon 15:04")
		}
		return "remind"
	case ActLabel, ActMove, ActRemoveLabel:
		if arg := a.Arg(); arg != "" && arg != "*" {
			return string(a.Kind()) + " " + arg
		}
	}
	return string(a.Kind())
}

func LookupSplit(name string) (Split, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "important", "inbox":
		return Important, true
	case "other":
		return Other, true
	case "starred":
		return Starred, true
	case "drafts", "draft":
		return Drafts, true
	case "sent":
		return Sent, true
	case "done":
		return Done, true
	case "reminders":
		return Reminders, true
	case "muted":
		return Muted, true
	case "spam":
		return SpamBox, true
	case "trash":
		return TrashBox, true
	case "all":
		return All, true
	default:
		return "", false
	}
}

func (t Thread) HasLabel(name string) bool {
	name = strings.TrimSpace(name)
	for _, l := range t.Labels {
		if strings.EqualFold(l, name) {
			return true
		}
	}
	return false
}

func (t *Thread) AddLabel(name string) {
	name = strings.TrimSpace(name)
	if name == "" || t.HasLabel(name) {
		return
	}
	t.Labels = append(t.Labels, name)
}

func (t *Thread) DropLabel(name string) {
	switch {
	case name == "*":
		t.Labels = nil
	case name == "":
		if n := len(t.Labels); n > 0 {
			t.Labels = t.Labels[:n-1]
		}
	default:
		out := t.Labels[:0]
		for _, l := range t.Labels {
			if !strings.EqualFold(l, name) {
				out = append(out, l)
			}
		}
		t.Labels = out
	}
}

func (t Thread) Tag() string {
	var parts []string
	if !t.Remind.IsZero() {
		parts = append(parts, t.Remind.Local().Format("Mon 15:04"))
	}
	parts = append(parts, t.Labels...)
	return strings.Join(parts, " ")
}

type Unsub struct {
	HTTP     string
	MailTo   string
	OneClick bool
}

func ParseUnsub(listUnsub, listUnsubPost string) Unsub {
	u := Unsub{OneClick: strings.Contains(listUnsubPost, "One-Click")}
	for _, part := range strings.Split(listUnsub, ",") {
		part = strings.TrimSpace(strings.Trim(part, "<>"))
		low := strings.ToLower(part)
		switch {
		case strings.HasPrefix(low, "mailto:"):
			if u.MailTo != "" {
				continue
			}
			u.MailTo = strings.TrimSpace(part[len("mailto:"):])
			if i := strings.IndexByte(u.MailTo, '?'); i >= 0 {
				u.MailTo = u.MailTo[:i]
			}
		case strings.HasPrefix(low, "https://") || strings.HasPrefix(low, "http://"):
			if u.HTTP == "" {
				u.HTTP = part
			}
		}
	}
	return u
}

func (u Unsub) Empty() bool {
	return u.HTTP == "" && u.MailTo == ""
}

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
