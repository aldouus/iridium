package mail

import (
	"fmt"
	"strings"
)

type destKind int

const (
	DestLabel destKind = iota
	DestSplit
	DestStar
	DestRemind
	DestReject
)

type Dest struct {
	Name  string
	Kind  destKind
	Split Split
	err   string
}

func LookupDest(name string) Dest {
	n := strings.ToLower(strings.TrimSpace(name))
	d := Dest{Name: strings.TrimSpace(name)}
	switch n {
	case "":
		d.Kind = DestReject
		d.err = "need a destination"
	case "important", "inbox":
		d.Kind, d.Split = DestSplit, Important
	case "other":
		d.Kind, d.Split = DestSplit, Other
	case "starred":
		d.Kind = DestStar
	case "drafts", "draft":
		d.Kind, d.Split = DestSplit, Drafts
	case "sent":
		d.Kind, d.Split = DestSplit, Sent
	case "done":
		d.Kind, d.Split = DestSplit, Done
	case "reminders", "remind", "snoozed", "snooze":
		d.Kind = DestRemind
		d.err = "use h to remind"
	case "muted":
		d.Kind = DestReject
		d.err = "cannot move to muted"
	case "spam":
		d.Kind, d.Split = DestSplit, SpamBox
	case "trash":
		d.Kind, d.Split = DestSplit, TrashBox
	case "all":
		d.Kind = DestReject
		d.err = "cannot move to all"
	default:
		d.Kind = DestLabel
	}
	return d
}

func (d Dest) Error() string {
	if d.err != "" {
		return d.err
	}
	return ""
}

func (d Dest) Apply(t *Thread) error {
	switch d.Kind {
	case DestReject, DestRemind:
		return fmt.Errorf("%s", d.Error())
	case DestStar:
		t.Starred = true
	case DestSplit:
		t.moveTo(d.Split)
	case DestLabel:
		t.AddLabel(d.Name)
		t.Done = true
		t.Unread = false
	}
	return nil
}

func (t *Thread) moveTo(sp Split) {
	switch sp {
	case TrashBox:
		t.Trash = true
	case SpamBox:
		t.Spam = true
	case Done:
		t.Done = true
		t.Unread = false
	case Drafts:
		t.Draft = true
	case Sent:
		t.SentBox = true
	case Important, Other:
		t.Split = sp
		t.Done = false
		t.Trash = false
		t.Spam = false
		t.Draft = false
		t.SentBox = false
	}
}
