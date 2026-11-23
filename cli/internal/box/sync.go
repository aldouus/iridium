package box

import (
	"context"
	"time"

	"iridium/internal/mail"
	"iridium/internal/session"
)

// GmailSync fetches mail with an access token minted by the backend.
type GmailSync struct {
	Session *session.Session
}

func NewGmailSync(s *session.Session) *GmailSync {
	return &GmailSync{Session: s}
}

func (g *GmailSync) gmail(ctx context.Context) (*mail.Gmail, error) {
	tok, err := g.Session.Access(ctx)
	if err != nil {
		return nil, err
	}
	return mail.NewGmail(tok), nil
}

func (g *GmailSync) Pull(ctx context.Context, history string) (Pull, error) {
	gm, err := g.gmail(ctx)
	if err != nil {
		return Pull{}, err
	}
	if history == "" {
		return g.full(ctx, gm)
	}
	ids, gone, latest, err := gm.Changed(ctx, history)
	if err != nil {
		return Pull{}, err
	}
	pull := Pull{History: latest, Delete: gone, Full: map[string]bool{}}
	for _, id := range ids {
		th, err := gm.Get(ctx, id)
		if err != nil {
			continue
		}
		pull.Threads = append(pull.Threads, th)
		pull.Full[id] = true
	}
	return pull, nil
}

func (g *GmailSync) full(ctx context.Context, gm *mail.Gmail) (Pull, error) {
	splits := []mail.Split{mail.Important, mail.Other, mail.Starred, mail.Drafts, mail.Sent, mail.Done, mail.Muted, mail.SpamBox, mail.TrashBox}
	pull := Pull{Full: map[string]bool{}, Muted: map[string]bool{}}
	seen := map[string]bool{}
	for _, split := range splits {
		list, err := gm.List(ctx, split)
		if err != nil {
			return Pull{}, err
		}
		for _, th := range list {
			if seen[th.ID] {
				if split == mail.Muted {
					pull.Muted[th.ID] = true
				}
				continue
			}
			seen[th.ID] = true
			if split == mail.Muted {
				pull.Muted[th.ID] = true
				th.Muted = true
			}
			pull.Threads = append(pull.Threads, th)
		}
	}
	id, err := gm.HistoryID(ctx)
	if err != nil {
		return Pull{}, err
	}
	pull.History = id
	return pull, nil
}

func (g *GmailSync) Push(ctx context.Context, op Op) error {
	gm, err := g.gmail(ctx)
	if err != nil {
		return err
	}
	switch op.Kind {
	case "send":
		return gm.Send(ctx, op.Send)
	case "labels":
		return gm.ModifyLabels(ctx, op.Thread, op.Add, op.Remove)
	case "label":
		name := ""
		if len(op.Add) > 0 {
			name = op.Add[0]
		}
		return gm.ApplyLabel(ctx, op.Thread, name, string(op.Action))
	default:
		return gm.Modify(ctx, op.Thread, op.Action)
	}
}

func (g *GmailSync) Hydrate(ctx context.Context, id string) (mail.Thread, error) {
	gm, err := g.gmail(ctx)
	if err != nil {
		return mail.Thread{}, err
	}
	return gm.Get(ctx, id)
}

func (g *GmailSync) Remind(ctx context.Context, threadID string, at time.Time) (string, error) {
	return g.Session.Remind(ctx, threadID, at)
}

func (g *GmailSync) CancelRemind(ctx context.Context, id string) error {
	return g.Session.CancelRemind(ctx, id)
}

func (g *GmailSync) Search(ctx context.Context, q string) ([]mail.Thread, error) {
	gm, err := g.gmail(ctx)
	if err != nil {
		return nil, err
	}
	return gm.Search(ctx, q)
}

func (g *GmailSync) Unsubscribe(ctx context.Context, threadID string) error {
	gm, err := g.gmail(ctx)
	if err != nil {
		return err
	}
	return gm.UnsubscribeThread(ctx, threadID)
}

func (g *GmailSync) Events(ctx context.Context) ([]mail.Thread, error) {
	gm, err := g.gmail(ctx)
	if err != nil {
		return nil, err
	}
	return gm.Events(ctx)
}

func (g *GmailSync) Spaces(ctx context.Context) ([]mail.Thread, error) {
	gm, err := g.gmail(ctx)
	if err != nil {
		return nil, err
	}
	return gm.Spaces(ctx)
}
