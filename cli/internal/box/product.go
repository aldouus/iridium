package box

import (
	"context"
	"fmt"
	"strings"
	"time"

	"iridium/internal/mail"
)

func (b *Box) sideList(ctx context.Context, split mail.Split) ([]mail.Thread, error) {
	type side interface {
		Events(context.Context) ([]mail.Thread, error)
		Spaces(context.Context) ([]mail.Thread, error)
	}
	s, ok := b.syncer.(side)
	if !ok {
		return nil, fmt.Errorf("%s unavailable", split)
	}
	if split == mail.Calendar {
		return s.Events(ctx)
	}
	return s.Spaces(ctx)
}

func (b *Box) ApplyLabel(ctx context.Context, id, name, mode string) error {
	b.mu.Lock()
	th, _, ok := b.loadLocked(id)
	if !ok {
		b.mu.Unlock()
		return fmt.Errorf("not found")
	}
	next := mail.Relabel(th, name, mode)
	b.saveLocked(next, b.fullLocked(id), 0)
	op := Op{Kind: "label", Thread: id, Action: mail.Action(mode), Add: []string{name}, Before: th}
	op.ID = b.enqueueLocked(op)
	b.noteUndoLocked(op.ID, th)
	b.mu.Unlock()
	if err := b.flush(ctx); err != nil {
		return err
	}
	if b.syncer == nil {
		return nil
	}
	remote, err := b.syncer.Hydrate(ctx, id)
	if err != nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.pendingLocked(id) {
		b.saveLocked(remote, true, time.Now().UnixMilli())
	}
	return nil
}

func (b *Box) Unsubscribe(ctx context.Context, id string) error {
	type unsub interface {
		Unsubscribe(context.Context, string) error
	}
	s, ok := b.syncer.(unsub)
	if !ok {
		return fmt.Errorf("unsubscribe unavailable")
	}
	if err := s.Unsubscribe(ctx, id); err != nil {
		return err
	}
	return b.Modify(ctx, id, mail.ActDone)
}

func (b *Box) Query(ctx context.Context, q string) ([]mail.Thread, error) {
	type searcher interface {
		Search(context.Context, string) ([]mail.Thread, error)
	}
	s, ok := b.syncer.(searcher)
	if !ok {
		return nil, fmt.Errorf("search unavailable")
	}
	threads, err := s.Search(ctx, q)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range threads {
		mail.Derive(&threads[i])
		b.saveLocked(threads[i], threads[i].Subject != "", int64(len(threads)-i))
	}
	return threads, nil
}

func (b *Box) Schedule(ctx context.Context, threadID string, at time.Time, raw []byte) error {
	if b.sess == nil {
		return fmt.Errorf("not signed in")
	}
	return b.sess.Schedule(ctx, threadID, at, raw)
}

func (b *Box) Snippets(ctx context.Context) ([]mail.Snippet, error) {
	if b.sess == nil {
		return nil, fmt.Errorf("not signed in")
	}
	return b.sess.Snippets(ctx)
}

func (b *Box) SaveSnippet(ctx context.Context, name, body string) error {
	if b.sess == nil {
		return fmt.Errorf("not signed in")
	}
	return b.sess.SaveSnippet(ctx, name, body)
}

func (b *Box) prepareSend(ctx context.Context, req *mail.SendReq) {
	if b.sess == nil || req == nil || req.Draft {
		return
	}
	mid := req.ThreadID
	if mid == "" {
		mid = "new"
	}
	who := ""
	if addrs := mail.ParseList(req.To); len(addrs) > 0 {
		who = addrs[0].Email
	}
	pixel, _, err := b.sess.Track(ctx, mid, mid, who, "")
	if err != nil || pixel == "" {
		return
	}
	req.PixelURL = pixel
	req.Links = map[string]string{}
	for _, target := range mail.HTTPLinks(req.Body) {
		_, link, err := b.sess.Track(ctx, mid, mid, who, target)
		if err != nil || link == "" {
			continue
		}
		req.Links[target] = link
	}
	if len(req.Links) == 0 {
		req.Links = nil
	}
}

func sideID(id string) bool {
	return strings.HasPrefix(id, "cal:") || strings.HasPrefix(id, "chat:")
}
