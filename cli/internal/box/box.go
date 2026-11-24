package box

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"iridium/internal/config"
	"iridium/internal/mail"
	"iridium/internal/session"
)

// Pull is one sync page. Threads from a list are partial; hydrated threads are not.
type Pull struct {
	History string
	Threads []mail.Thread
	Full    map[string]bool
	Delete  []string
	Muted   map[string]bool
}

// Op is one queued mutation. Before is the thread as it was when the op was queued.
type Op struct {
	ID         int64
	Kind       string
	Thread     string
	Action     mail.Action
	Remind     int64
	ReminderID string
	Send       mail.SendReq
	Add        []string
	Remove     []string
	Before     mail.Thread
}

// Syncer talks to Gmail with a short-lived access token and to the backend for reminders.
type Syncer interface {
	Pull(ctx context.Context, history string) (Pull, error)
	Push(ctx context.Context, op Op) error
	Hydrate(ctx context.Context, id string) (mail.Thread, error)
	Remind(ctx context.Context, threadID string, at time.Time) (string, error)
	CancelRemind(ctx context.Context, id string) error
}

// Box is the on-device mailbox. List and Get read SQLite. Writes land locally
// first, then retry until Gmail accepts them or a 4xx rolls them back.
type Box struct {
	mu     sync.Mutex
	db     *sql.DB
	syncer Syncer
	sess   *session.Session
}

func Open(sess *session.Session) (*Box, error) {
	if sess == nil {
		return nil, fmt.Errorf("no session")
	}
	if sess.Account == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := sess.RefreshAccounts(ctx); err != nil && sess.Account == "" {
			return nil, err
		}
		_ = sess.Save()
	}
	if sess.Account == "" {
		return nil, fmt.Errorf("no connected account")
	}
	db, err := openDB(config.MailboxPath(sess.Account))
	if err != nil {
		return nil, err
	}
	return &Box{db: db, syncer: NewGmailSync(sess), sess: sess}, nil
}

var memSeq int

func NewMemory(syncer Syncer) (*Box, error) {
	memSeq++
	db, err := openDB(fmt.Sprintf("file:boxmem%d?mode=memory&cache=shared", memSeq))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return &Box{db: db, syncer: syncer}, nil
}

func openDB(path string) (*sql.DB, error) {
	dsn := path
	if path != "" && !strings.Contains(path, "mode=memory") && path != ":memory:" {
		if err := config.EnsureDir(); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(config.MailDir(), 0o700); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA busy_timeout=5000;`); err != nil {
		db.Close()
		return nil, err
	}
	if !strings.Contains(path, "mode=memory") {
		_, _ = db.Exec(`PRAGMA journal_mode=WAL;`)
	}
	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS threads (
  id TEXT PRIMARY KEY,
  doc TEXT NOT NULL,
  rank INTEGER NOT NULL,
  full INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS queue (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  kind TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  action TEXT NOT NULL,
  remind INTEGER NOT NULL,
  reminder_id TEXT NOT NULL,
  send_json TEXT NOT NULL,
  add_json TEXT NOT NULL,
  remove_json TEXT NOT NULL,
  before_json TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS undo (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  queue_id INTEGER NOT NULL,
  thread_id TEXT NOT NULL,
  before_json TEXT NOT NULL,
  reminder_id TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS meta (
  k TEXT PRIMARY KEY,
  v TEXT NOT NULL
);`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func (b *Box) Accounts() []string {
	if b.sess == nil {
		return nil
	}
	return append([]string(nil), b.sess.Accounts...)
}

func (b *Box) Current() string {
	if b.sess == nil {
		return ""
	}
	return b.sess.Account
}

func (b *Box) Switch(email string) error {
	if b.sess == nil {
		return fmt.Errorf("no session")
	}
	email = strings.ToLower(strings.TrimSpace(email))
	found := false
	for _, a := range b.sess.Accounts {
		if strings.EqualFold(a, email) {
			found = true
			email = a
			break
		}
	}
	if !found {
		return fmt.Errorf("unknown account")
	}
	db, err := openDB(config.MailboxPath(email))
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.db != nil {
		_ = b.db.Close()
	}
	b.db = db
	b.sess.Account = email
	b.sess.ForgetAccess()
	b.syncer = NewGmailSync(b.sess)
	return b.sess.Save()
}

func (b *Box) AddAccount(ctx context.Context) error {
	if b.sess == nil {
		return fmt.Errorf("no session")
	}
	return b.sess.AddAccount(ctx)
}

func (b *Box) AutoDraft(ctx context.Context, threadID string) error {
	if b.sess == nil {
		return fmt.Errorf("no session")
	}
	return b.sess.AutoDraft(ctx, threadID)
}

func (b *Box) Next(ctx context.Context) (mail.Wake, error) {
	if b.sess == nil {
		<-ctx.Done()
		return mail.Wake{}, ctx.Err()
	}
	return b.sess.Next(ctx)
}

func (b *Box) List(ctx context.Context, split mail.Split) ([]mail.Thread, error) {
	if split == mail.Calendar || split == mail.Chat {
		return b.sideList(ctx, split)
	}
	b.releaseDue(ctx)
	err := b.sync(ctx, false)
	rows := b.all()
	if err != nil && len(rows) == 0 {
		return nil, err
	}
	out := make([]mail.Thread, 0, len(rows))
	for _, t := range rows {
		if inSplit(t, split) {
			t.Split = split
			out = append(out, t)
		}
	}
	return out, nil
}

func (b *Box) Get(ctx context.Context, id string) (mail.Thread, error) {
	if sideID(id) {
		return mail.Thread{}, fmt.Errorf("not a message")
	}
	th, full, ok := b.load(id)
	if b.syncer != nil && (!ok || !full) {
		remote, err := b.syncer.Hydrate(ctx, id)
		if err == nil {
			b.mu.Lock()
			b.upsertLocked(remote, true, time.Now().UnixMilli())
			b.mu.Unlock()
			return remote, nil
		}
		if ok {
			return th, nil
		}
		return mail.Thread{}, err
	}
	if !ok {
		return mail.Thread{}, fmt.Errorf("not found")
	}
	return th, nil
}

func (b *Box) Modify(ctx context.Context, id string, act mail.Action) error {
	b.mu.Lock()
	th, _, ok := b.loadLocked(id)
	if !ok {
		b.mu.Unlock()
		return fmt.Errorf("not found")
	}
	next, err := mail.Apply(th, act, time.Now())
	if err != nil {
		b.mu.Unlock()
		return err
	}
	remind := int64(0)
	if !next.Remind.IsZero() {
		remind = next.Remind.UnixMilli()
	}
	b.saveLocked(next, b.fullLocked(id), 0)
	op := Op{Kind: "modify", Thread: id, Action: act, Remind: remind, Before: th}
	op.ID = b.enqueueLocked(op)
	b.noteUndoLocked(op.ID, th)
	b.mu.Unlock()
	return b.flush(ctx)
}

func (b *Box) Send(ctx context.Context, req mail.SendReq) error {
	if strings.TrimSpace(req.To) == "" && !req.Draft {
		return fmt.Errorf("need a recipient")
	}
	if !req.Draft {
		b.prepareSend(ctx, &req)
	}
	localID := fmt.Sprintf("local-%d", time.Now().UnixNano())
	th := mail.Thread{
		ID:      localID,
		Sender:  req.From,
		To:      req.To,
		Cc:      req.Cc,
		Subject: req.Subject,
		Snippet: mail.Truncate(req.Body, 80),
		Body:    req.Body,
		Draft:   req.Draft,
		SentBox: !req.Draft,
		Labels:  []string{"SENT"},
	}
	if req.Draft {
		th.Labels = []string{"DRAFT"}
		th.SentBox = false
	}
	mail.Derive(&th)
	b.mu.Lock()
	b.saveLocked(th, true, time.Now().UnixMilli())
	if req.AndDone && !req.Draft && req.ThreadID != "" {
		if cur, _, ok := b.loadLocked(req.ThreadID); ok {
			if next, err := mail.Apply(cur, mail.ActDone, time.Now()); err == nil {
				b.saveLocked(next, b.fullLocked(req.ThreadID), 0)
			}
		}
	}
	op := Op{Kind: "send", Thread: localID, Send: req, Before: mail.Thread{ID: localID}}
	op.ID = b.enqueueLocked(op)
	b.mu.Unlock()
	return b.flush(ctx)
}

func (b *Box) Undo(ctx context.Context) error {
	b.mu.Lock()
	row, ok := b.popUndoLocked()
	if !ok {
		b.mu.Unlock()
		return fmt.Errorf("nothing to undo")
	}
	var before mail.Thread
	if err := json.Unmarshal([]byte(row.before), &before); err != nil {
		b.mu.Unlock()
		return err
	}
	current, _, has := b.loadLocked(row.thread)
	b.saveLocked(before, b.fullLocked(row.thread), 0)
	reminderID := row.reminder
	if row.queueID != 0 {
		b.deleteQueueLocked(row.queueID)
		b.mu.Unlock()
		if reminderID != "" && b.syncer != nil {
			_ = b.syncer.CancelRemind(ctx, reminderID)
		}
		return nil
	}
	add, remove := mail.LabelDelta(current.Labels, before.Labels)
	if !has {
		add, remove = nil, nil
	}
	var opID int64
	if len(add)+len(remove) > 0 {
		opID = b.enqueueLocked(Op{Kind: "labels", Thread: row.thread, Add: add, Remove: remove})
	}
	b.mu.Unlock()
	if reminderID != "" && b.syncer != nil {
		_ = b.syncer.CancelRemind(ctx, reminderID)
	}
	if opID == 0 {
		return nil
	}
	return b.flush(ctx)
}

func (b *Box) releaseDue(ctx context.Context) {
	now := time.Now()
	for _, th := range b.all() {
		if !th.Remind.IsZero() && !th.Remind.After(now) {
			_ = b.Modify(ctx, th.ID, mail.ActUndone)
		}
	}
}

func (b *Box) sync(ctx context.Context, retried bool) error {
	if b.syncer == nil {
		return nil
	}
	if err := b.flush(ctx); err != nil && mail.Permanent(err) {
		return err
	}
	history := b.meta("history")
	pull, err := b.syncer.Pull(ctx, history)
	if err != nil {
		if history != "" && !retried && isNotFound(err) {
			b.setMeta("history", "")
			return b.sync(ctx, true)
		}
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	base := time.Now().UnixMilli()
	for i, th := range pull.Threads {
		if b.pendingLocked(th.ID) {
			continue
		}
		if pull.Muted[th.ID] {
			th.Muted = true
		}
		full := pull.Full[th.ID]
		b.upsertLocked(th, full, base-int64(i))
	}
	for _, id := range pull.Delete {
		if b.pendingLocked(id) {
			continue
		}
		_, _ = b.db.Exec(`DELETE FROM threads WHERE id = ?`, id)
	}
	if pull.History != "" {
		_, _ = b.db.Exec(`INSERT OR REPLACE INTO meta(k, v) VALUES('history', ?)`, pull.History)
	}
	return nil
}

func isNotFound(err error) bool {
	var api *mail.APIError
	if ok := asAPI(err, &api); ok {
		return api.Status == 404
	}
	return false
}

func asAPI(err error, api **mail.APIError) bool {
	if err == nil {
		return false
	}
	e, ok := err.(*mail.APIError)
	if ok {
		*api = e
		return true
	}
	return false
}

func (b *Box) flush(ctx context.Context) error {
	if b.syncer == nil {
		return nil
	}
	for {
		b.mu.Lock()
		op, ok := b.nextQueueLocked()
		b.mu.Unlock()
		if !ok {
			return nil
		}
		if op.Kind == "modify" && op.Action == mail.ActRemind && op.ReminderID == "" && op.Remind > 0 {
			id, err := b.syncer.Remind(ctx, op.Thread, time.UnixMilli(op.Remind))
			if err != nil {
				if mail.Permanent(err) {
					b.rollback(op)
					return err
				}
				return nil
			}
			op.ReminderID = id
			b.mu.Lock()
			_, _ = b.db.Exec(`UPDATE queue SET reminder_id = ? WHERE id = ?`, id, op.ID)
			_, _ = b.db.Exec(`UPDATE undo SET reminder_id = ? WHERE queue_id = ?`, id, op.ID)
			if th, full, ok := b.loadLocked(op.Thread); ok {
				th.ReminderID = id
				b.saveLocked(th, full, 0)
			}
			b.mu.Unlock()
		}
		err := b.syncer.Push(ctx, op)
		if err == nil {
			b.mu.Lock()
			b.deleteQueueLocked(op.ID)
			_, _ = b.db.Exec(`UPDATE undo SET queue_id = 0 WHERE queue_id = ?`, op.ID)
			if op.Kind == "send" && strings.HasPrefix(op.Thread, "local-") {
				_, _ = b.db.Exec(`DELETE FROM threads WHERE id = ?`, op.Thread)
			}
			b.mu.Unlock()
			continue
		}
		if mail.Permanent(err) {
			b.rollback(op)
			return err
		}
		return nil
	}
}

func (b *Box) rollback(op Op) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if op.Kind == "send" {
		_, _ = b.db.Exec(`DELETE FROM threads WHERE id = ?`, op.Thread)
		b.deleteQueueLocked(op.ID)
		return
	}
	if op.Before.ID != "" {
		b.saveLocked(op.Before, b.fullLocked(op.Thread), 0)
	}
	var later []Op
	rows, err := b.db.Query(`SELECT id, kind, thread_id, action, remind, reminder_id, send_json, add_json, remove_json, before_json FROM queue WHERE id > ? ORDER BY id`, op.ID)
	if err == nil {
		later = scanOps(rows)
		rows.Close()
	}
	b.deleteQueueLocked(op.ID)
	_, _ = b.db.Exec(`DELETE FROM undo WHERE queue_id = ?`, op.ID)
	for _, rest := range later {
		if rest.Kind != "modify" {
			continue
		}
		cur, full, ok := b.loadLocked(rest.Thread)
		if !ok {
			continue
		}
		next, err := mail.Apply(cur, rest.Action, time.UnixMilli(rest.Remind))
		if err != nil {
			continue
		}
		if rest.Remind > 0 {
			next.Remind = time.UnixMilli(rest.Remind)
		}
		b.saveLocked(next, full, 0)
	}
}

func (b *Box) upsertLocked(th mail.Thread, full bool, rank int64) {
	if prev, prevFull, ok := b.loadLocked(th.ID); ok && prevFull && !full {
		th.Body = prev.Body
		th.Attachments = prev.Attachments
		th.MessageID = prev.MessageID
		th.References = prev.References
		th.ReplyTo = prev.ReplyTo
		th.LastFrom = prev.LastFrom
		th.LastTo = prev.LastTo
		th.LastCc = prev.LastCc
		if th.ReminderID == "" {
			th.ReminderID = prev.ReminderID
		}
		if prev.Muted {
			th.Muted = true
		}
		if !prev.Remind.IsZero() {
			th.Remind = prev.Remind
		}
		full = true
	}
	b.saveLocked(th, full, rank)
}

func (b *Box) saveLocked(th mail.Thread, full bool, rank int64) {
	mail.Derive(&th)
	if rank == 0 {
		var existing int64
		_ = b.db.QueryRow(`SELECT rank FROM threads WHERE id = ?`, th.ID).Scan(&existing)
		if existing != 0 {
			rank = existing
		} else {
			rank = time.Now().UnixMilli()
		}
	}
	raw, _ := json.Marshal(th)
	flag := 0
	if full {
		flag = 1
	}
	_, _ = b.db.Exec(`INSERT OR REPLACE INTO threads(id, doc, rank, full) VALUES(?, ?, ?, ?)`, th.ID, string(raw), rank, flag)
}

func (b *Box) load(id string) (mail.Thread, bool, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.loadLocked(id)
}

func (b *Box) loadLocked(id string) (mail.Thread, bool, bool) {
	var doc string
	var full int
	err := b.db.QueryRow(`SELECT doc, full FROM threads WHERE id = ?`, id).Scan(&doc, &full)
	if err != nil {
		return mail.Thread{}, false, false
	}
	var th mail.Thread
	if json.Unmarshal([]byte(doc), &th) != nil {
		return mail.Thread{}, false, false
	}
	return th, full == 1, true
}

func (b *Box) fullLocked(id string) bool {
	_, full, _ := b.loadLocked(id)
	return full
}

func (b *Box) all() []mail.Thread {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.db.Query(`SELECT doc FROM threads ORDER BY rank DESC`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []mail.Thread
	for rows.Next() {
		var doc string
		if rows.Scan(&doc) != nil {
			continue
		}
		var th mail.Thread
		if json.Unmarshal([]byte(doc), &th) == nil {
			out = append(out, th)
		}
	}
	return out
}

func (b *Box) enqueueLocked(op Op) int64 {
	send, _ := json.Marshal(op.Send)
	add, _ := json.Marshal(op.Add)
	remove, _ := json.Marshal(op.Remove)
	before, _ := json.Marshal(op.Before)
	res, err := b.db.Exec(`INSERT INTO queue(kind, thread_id, action, remind, reminder_id, send_json, add_json, remove_json, before_json) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		op.Kind, op.Thread, string(op.Action), op.Remind, op.ReminderID, string(send), string(add), string(remove), string(before))
	if err != nil {
		return 0
	}
	id, _ := res.LastInsertId()
	return id
}

func (b *Box) noteUndoLocked(queueID int64, before mail.Thread) {
	raw, _ := json.Marshal(before)
	_, _ = b.db.Exec(`INSERT INTO undo(queue_id, thread_id, before_json, reminder_id) VALUES(?, ?, ?, ?)`, queueID, before.ID, string(raw), before.ReminderID)
}

type undoRow struct {
	queueID  int64
	thread   string
	before   string
	reminder string
}

func (b *Box) popUndoLocked() (undoRow, bool) {
	var row undoRow
	err := b.db.QueryRow(`SELECT queue_id, thread_id, before_json, reminder_id FROM undo ORDER BY id DESC LIMIT 1`).Scan(&row.queueID, &row.thread, &row.before, &row.reminder)
	if err != nil {
		return undoRow{}, false
	}
	_, _ = b.db.Exec(`DELETE FROM undo WHERE id = (SELECT id FROM undo ORDER BY id DESC LIMIT 1)`)
	return row, true
}

func (b *Box) nextQueueLocked() (Op, bool) {
	rows, err := b.db.Query(`SELECT id, kind, thread_id, action, remind, reminder_id, send_json, add_json, remove_json, before_json FROM queue ORDER BY id LIMIT 1`)
	if err != nil {
		return Op{}, false
	}
	ops := scanOps(rows)
	rows.Close()
	if len(ops) == 0 {
		return Op{}, false
	}
	return ops[0], true
}

func scanOps(rows *sql.Rows) []Op {
	var out []Op
	for rows.Next() {
		var op Op
		var action, send, add, remove, before string
		if rows.Scan(&op.ID, &op.Kind, &op.Thread, &action, &op.Remind, &op.ReminderID, &send, &add, &remove, &before) != nil {
			continue
		}
		op.Action = mail.Action(action)
		_ = json.Unmarshal([]byte(send), &op.Send)
		_ = json.Unmarshal([]byte(add), &op.Add)
		_ = json.Unmarshal([]byte(remove), &op.Remove)
		_ = json.Unmarshal([]byte(before), &op.Before)
		out = append(out, op)
	}
	return out
}

func (b *Box) deleteQueueLocked(id int64) {
	_, _ = b.db.Exec(`DELETE FROM queue WHERE id = ?`, id)
}

func (b *Box) pendingLocked(id string) bool {
	var n int
	_ = b.db.QueryRow(`SELECT COUNT(*) FROM queue WHERE thread_id = ?`, id).Scan(&n)
	return n > 0
}

func (b *Box) meta(k string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var v string
	_ = b.db.QueryRow(`SELECT v FROM meta WHERE k = ?`, k).Scan(&v)
	return v
}

func (b *Box) setMeta(k, v string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, _ = b.db.Exec(`INSERT OR REPLACE INTO meta(k, v) VALUES(?, ?)`, k, v)
}

func inSplit(t mail.Thread, split mail.Split) bool {
	in := has(t.Labels, "INBOX")
	other := has(t.Labels, "CATEGORY_PROMOTIONS") || has(t.Labels, "CATEGORY_SOCIAL") || has(t.Labels, "CATEGORY_UPDATES") || has(t.Labels, "CATEGORY_FORUMS")
	switch split {
	case mail.Important:
		return in && !other && !t.Trash && !t.Spam
	case mail.Other:
		return in && other
	case mail.Starred:
		return t.Starred && !t.Trash && !t.Spam
	case mail.Drafts:
		return t.Draft
	case mail.Sent:
		return t.SentBox && !t.Draft
	case mail.Done:
		return t.Done && !t.Muted && t.Remind.IsZero()
	case mail.Reminders:
		return !t.Remind.IsZero()
	case mail.Muted:
		return t.Muted
	case mail.SpamBox:
		return t.Spam
	case mail.TrashBox:
		return t.Trash
	default:
		return !t.Trash && !t.Spam
	}
}

func has(labels []string, want string) bool {
	for _, l := range labels {
		if l == want {
			return true
		}
	}
	return false
}
