package worker

import (
	"context"
	"fmt"
	"time"

	"mail/internal/auth"
	"mail/internal/domain"
	"mail/internal/realtime"
	"mail/internal/store"
)

type Mailer interface {
	SendRaw(ctx context.Context, accessToken, raw, threadID string) error
	CreateDraft(ctx context.Context, accessToken, threadID, raw string) (string, error)
}

type Worker struct {
	Store  store.Store
	Hub    *realtime.Hub
	Auth   *auth.Service
	Mail   Mailer
	Period time.Duration
}

func New(st store.Store, hub *realtime.Hub, authSvc *auth.Service, mail Mailer) *Worker {
	return &Worker{Store: st, Hub: hub, Auth: authSvc, Mail: mail, Period: 15 * time.Second}
}

func (w *Worker) Run(ctx context.Context) {
	if w.Period <= 0 {
		w.Period = 15 * time.Second
	}
	w.Tick(ctx, time.Now())
	tick := time.NewTicker(w.Period)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			w.Tick(ctx, now)
		}
	}
}

func (w *Worker) Tick(ctx context.Context, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	unix := now.Unix()
	w.Store.PurgeExpired(unix)
	for _, r := range w.Store.DueReminders(unix) {
		if ctx.Err() != nil {
			return
		}
		r.State = "fired"
		w.Store.PutReminder(r)
		w.publish(domain.EventReminderFired, r.AccountID, r.ThreadID, r)
	}
	for _, item := range w.Store.DueOutbox(unix) {
		if ctx.Err() != nil {
			return
		}
		w.processOutbox(ctx, item)
	}
	for _, d := range w.Store.PendingAutoDrafts() {
		if ctx.Err() != nil {
			return
		}
		w.processDraft(ctx, d, now)
	}
}

func (w *Worker) processOutbox(ctx context.Context, item domain.OutboxItem) {
	if item.Raw != "" {
		if tok, ok := w.access(ctx, item.AccountID); ok {
			if err := w.Mail.SendRaw(ctx, tok, item.Raw, item.ThreadID); err != nil {
				item.State = "failed"
				w.Store.PutOutbox(item)
				return
			}
			item.State = "sent"
			w.Store.PutOutbox(item)
			w.publish(domain.EventOutboxChanged, item.AccountID, item.ThreadID, item)
			return
		}
		item.State = "failed"
		w.Store.PutOutbox(item)
		return
	}
	item.State = "due"
	w.Store.PutOutbox(item)
	w.publish(domain.EventOutboxChanged, item.AccountID, item.ThreadID, item)
}

func (w *Worker) processDraft(ctx context.Context, d domain.AutoDraft, now time.Time) {
	d.UpdatedAt = now.UnixMilli()
	tok, ok := w.access(ctx, d.AccountID)
	if !ok {
		d.State = "failed"
		w.Store.PutAutoDraft(d)
		return
	}
	id, err := w.Mail.CreateDraft(ctx, tok, d.ThreadID, placeholderMIME(d))
	if err != nil {
		d.State = "failed"
		w.Store.PutAutoDraft(d)
		return
	}
	d.GmailDraftID = id
	d.State = "ready"
	w.Store.PutAutoDraft(d)
	w.publish(domain.EventAutoDraftReady, d.AccountID, d.ThreadID, d)
}

func (w *Worker) access(ctx context.Context, email string) (string, bool) {
	if w.Auth == nil || w.Mail == nil {
		return "", false
	}
	acc, ok := w.Store.GetAccount(email)
	if !ok {
		return "", false
	}
	tok, err := w.Auth.Token(ctx, acc.UserID, acc.Email)
	if err != nil || tok.AccessToken == "" {
		return "", false
	}
	return tok.AccessToken, true
}

func (w *Worker) publish(typ, accountID, threadID string, payload any) {
	if w.Hub == nil {
		return
	}
	w.Hub.Publish(domain.NewEvent(typ, accountID, threadID, payload))
}

func placeholderMIME(d domain.AutoDraft) string {
	kind := d.Type
	if kind == "" {
		kind = "response"
	}
	return fmt.Sprintf("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nSubject: Auto draft\r\n\r\n[%s draft for %s]\r\n", kind, d.ThreadID)
}
