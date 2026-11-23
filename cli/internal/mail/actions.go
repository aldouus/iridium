package mail

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// APIError is a Gmail HTTP failure. 4xx other than 408 and 429 is permanent.
type APIError struct {
	Op     string
	Status int
}

func (e *APIError) Error() string {
	if e == nil {
		return "gmail"
	}
	return fmt.Sprintf("gmail %s: %d", e.Op, e.Status)
}

func Permanent(err error) bool {
	var api *APIError
	if !errors.As(err, &api) {
		return false
	}
	return api.Status >= 400 && api.Status < 500 && api.Status != 408 && api.Status != 429
}

func Derive(t *Thread) {
	if t == nil {
		return
	}
	t.Unread = hasLabel(t.Labels, "UNREAD")
	t.Starred = hasLabel(t.Labels, "STARRED")
	t.Trash = hasLabel(t.Labels, "TRASH")
	t.Spam = hasLabel(t.Labels, "SPAM")
	t.Draft = hasLabel(t.Labels, "DRAFT")
	t.SentBox = hasLabel(t.Labels, "SENT")
	t.Done = !hasLabel(t.Labels, "INBOX") && !t.Trash && !t.Spam && !t.Draft && !t.SentBox
}

// Apply updates a local thread the way the matching Gmail label change would.
func Apply(t Thread, act Action, now time.Time) (Thread, error) {
	switch act {
	case ActDone:
		t.Labels = without(t.Labels, "INBOX", "UNREAD")
	case ActUndone:
		t.Labels = with(t.Labels, "INBOX")
		t.Labels = without(t.Labels, "TRASH", "SPAM")
		t.Muted = false
		t.Remind = time.Time{}
		t.ReminderID = ""
	case ActStar:
		t.Labels = with(t.Labels, "STARRED")
	case ActUnstar:
		t.Labels = without(t.Labels, "STARRED")
	case ActRead:
		t.Labels = without(t.Labels, "UNREAD")
	case ActUnread:
		t.Labels = with(t.Labels, "UNREAD")
	case ActTrash:
		t.Labels = with(t.Labels, "TRASH")
		t.Labels = without(t.Labels, "INBOX")
	case ActSpam:
		t.Labels = with(t.Labels, "SPAM")
		t.Labels = without(t.Labels, "INBOX")
	case ActMute:
		t.Muted = true
		t.Labels = without(t.Labels, "INBOX")
	case ActRemind:
		t.Labels = without(t.Labels, "INBOX", "UNREAD")
		if t.Remind.IsZero() {
			t.Remind = NextMorning(now)
		}
	default:
		return t, &APIError{Op: string(act), Status: 400}
	}
	Derive(&t)
	return t, nil
}

func LabelChange(act Action) (add, remove []string, ok bool) {
	switch act {
	case ActDone, ActRemind:
		return nil, []string{"INBOX", "UNREAD"}, true
	case ActUndone:
		return []string{"INBOX"}, []string{"TRASH", "SPAM"}, true
	case ActStar:
		return []string{"STARRED"}, nil, true
	case ActUnstar:
		return nil, []string{"STARRED"}, true
	case ActRead:
		return nil, []string{"UNREAD"}, true
	case ActUnread:
		return []string{"UNREAD"}, nil, true
	case ActTrash:
		return []string{"TRASH"}, []string{"INBOX"}, true
	case ActSpam:
		return []string{"SPAM"}, []string{"INBOX"}, true
	case ActMute:
		return nil, []string{"INBOX"}, true
	default:
		return nil, nil, false
	}
}

func NextMorning(now time.Time) time.Time {
	y, m, d := now.Date()
	morning := time.Date(y, m, d, 8, 0, 0, 0, now.Location())
	if !morning.After(now) {
		morning = morning.Add(24 * time.Hour)
	}
	return morning
}

func LabelDelta(from, to []string) (add, remove []string) {
	have := map[string]bool{}
	want := map[string]bool{}
	for _, l := range from {
		have[l] = true
	}
	for _, l := range to {
		want[l] = true
	}
	for l := range want {
		if !have[l] {
			add = append(add, l)
		}
	}
	for l := range have {
		if !want[l] {
			remove = append(remove, l)
		}
	}
	return add, remove
}

func with(labels []string, add ...string) []string {
	seen := map[string]bool{}
	for _, l := range labels {
		seen[l] = true
	}
	for _, l := range add {
		if !seen[l] {
			labels = append(labels, l)
			seen[l] = true
		}
	}
	return labels
}

func without(labels []string, drop ...string) []string {
	gone := map[string]bool{}
	for _, l := range drop {
		gone[l] = true
	}
	out := make([]string, 0, len(labels))
	for _, l := range labels {
		if !gone[l] {
			out = append(out, l)
		}
	}
	return out
}

// Wake is a server event. It carries no message body.
type Wake struct {
	Type     string
	Account  string
	ThreadID string
}

// Waker blocks until the backend has something the mailbox should apply.
type Waker interface {
	Next(ctx context.Context) (Wake, error)
}

// Switcher changes which connected account the local mailbox is showing.
type Switcher interface {
	Accounts() []string
	Current() string
	Switch(email string) error
}

// Drafter asks the backend to write an Auto Draft for a thread.
type Drafter interface {
	AutoDraft(ctx context.Context, threadID string) error
}

// Labeler adds, removes, moves, or clears a Gmail label. mode is add, remove, move, or clear.
type Labeler interface {
	ApplyLabel(ctx context.Context, threadID, name, mode string) error
}

// Unsubscriber runs Gmail's unsubscribe, then one-click List-Unsubscribe.
type Unsubscriber interface {
	Unsubscribe(ctx context.Context, threadID string) error
}

// Querier runs a Gmail search query.
type Querier interface {
	Query(ctx context.Context, q string) ([]Thread, error)
}

// Scheduler stores a message on the backend until send_at.
type Scheduler interface {
	Schedule(ctx context.Context, threadID string, at time.Time, raw []byte) error
}

// SnippetBook is the account's saved replies.
type SnippetBook interface {
	Snippets(ctx context.Context) ([]Snippet, error)
	SaveSnippet(ctx context.Context, name, body string) error
}
