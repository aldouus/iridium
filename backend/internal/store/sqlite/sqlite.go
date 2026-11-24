package sqlite

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"mail/internal/domain"
	"mail/internal/secret"
	"mail/internal/store"
)

type DB struct {
	sql *sql.DB
	box *secret.Box
}

// SetSealer encrypts snippet HTML and scheduled-send MIME at rest.
// A nil box leaves those fields plaintext, which is the local-dev default.
func (d *DB) SetSealer(box *secret.Box) { d.box = box }

func (d *DB) seal(s string) string {
	if d.box == nil {
		return s
	}
	return d.box.Seal(s)
}

func (d *DB) open(s string) (string, bool) {
	if s == "" || d.box == nil || !secret.Sealed(s) {
		return s, true
	}
	plain, err := d.box.Open(s)
	if err != nil {
		return "", false
	}
	return plain, true
}

// SealMail rewrites plaintext snippet bodies and outbox MIME already on disk.
func (d *DB) SealMail() error {
	if d.box == nil {
		return nil
	}
	if err := d.sealColumn("snippets", "body_html", "account_id", "id"); err != nil {
		return err
	}
	return d.sealColumn("outbox", "raw", "account_id", "id")
}

func (d *DB) sealColumn(table, column, keyA, keyB string) error {
	q := fmt.Sprintf("SELECT %s, %s, %s FROM %s", keyA, keyB, column, table)
	rows, err := d.sql.Query(q)
	if err != nil {
		return err
	}
	defer rows.Close()
	type row struct{ a, b, val string }
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.a, &r.b, &r.val); err != nil {
			return err
		}
		if r.val == "" || secret.Sealed(r.val) {
			continue
		}
		pending = append(pending, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	upd := fmt.Sprintf("UPDATE %s SET %s = ? WHERE %s = ? AND %s = ?", table, column, keyA, keyB)
	for _, r := range pending {
		if _, err := d.sql.Exec(upd, d.seal(r.val), r.a, r.b); err != nil {
			return err
		}
	}
	return nil
}

func Open(path string) (*DB, error) {
	if path == "" {
		path = "mail.db"
	}
	dsn := path
	memory := path == ":memory:"
	if memory {
		dsn = "file:mail?mode=memory&cache=shared"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if memory {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(4)
	}
	if _, err := db.Exec(`PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000;`); err != nil {
		db.Close()
		return nil, err
	}
	if !memory {
		if _, err := db.Exec(`PRAGMA journal_mode=WAL;`); err != nil {
			db.Close()
			return nil, err
		}
	}
	d := &DB{sql: db}
	if err := d.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return d, nil
}

func (d *DB) Close() error { return d.sql.Close() }

var _ store.Store = (*DB)(nil)

func (d *DB) migrate() error {
	_, err := d.sql.Exec(`
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY,
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  token TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS auth_requests (
  state TEXT PRIMARY KEY,
  verifier TEXT NOT NULL,
  intent TEXT NOT NULL,
  user_id TEXT NOT NULL,
  expires_at INTEGER NOT NULL,
  redirect TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS exchanges (
  code TEXT PRIMARY KEY,
  session_token TEXT NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS accounts (
  email TEXT PRIMARY KEY,
  user_id TEXT NOT NULL,
  name TEXT NOT NULL,
  picture TEXT NOT NULL,
  access_token TEXT NOT NULL,
  refresh_token TEXT NOT NULL,
  token_expiry INTEGER NOT NULL,
  scopes TEXT NOT NULL,
  position INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS reminders (
  account_id TEXT NOT NULL,
  id TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  fire_at INTEGER NOT NULL,
  mode TEXT NOT NULL,
  cancel_on_reply INTEGER NOT NULL,
  state TEXT NOT NULL,
  PRIMARY KEY (account_id, id)
);
CREATE TABLE IF NOT EXISTS snippets (
  account_id TEXT NOT NULL,
  id TEXT NOT NULL,
  name TEXT NOT NULL,
  body_html TEXT NOT NULL,
  subject TEXT NOT NULL,
  shared INTEGER NOT NULL,
  PRIMARY KEY (account_id, id)
);
CREATE TABLE IF NOT EXISTS drafts (
  account_id TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  gmail_draft_id TEXT NOT NULL,
  type TEXT NOT NULL,
  state TEXT NOT NULL,
  model TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (account_id, thread_id)
);
CREATE TABLE IF NOT EXISTS profiles (
  account_id TEXT PRIMARY KEY,
  voice TEXT NOT NULL,
  facts TEXT NOT NULL,
  language TEXT NOT NULL,
  scheduling TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS opens (
  id TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  message_id TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  recipient TEXT NOT NULL,
  user_agent TEXT NOT NULL,
  device TEXT NOT NULL,
  recorded_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS open_tokens (
  token TEXT PRIMARY KEY,
  account_id TEXT NOT NULL,
  message_id TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  recipient TEXT NOT NULL,
  target_url TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS outbox (
  account_id TEXT NOT NULL,
  id TEXT NOT NULL,
  thread_id TEXT NOT NULL,
  send_at INTEGER NOT NULL,
  state TEXT NOT NULL,
  raw TEXT NOT NULL,
  PRIMARY KEY (account_id, id)
);
`)
	if err != nil {
		return err
	}
	if _, alterErr := d.sql.Exec(`ALTER TABLE auth_requests ADD COLUMN redirect TEXT NOT NULL DEFAULT ''`); alterErr != nil && !strings.Contains(alterErr.Error(), "duplicate column") {
		return alterErr
	}
	return nil
}

func (d *DB) PutUser(u domain.User) domain.User {
	if u.ID == "" {
		u.ID = domain.NewID()
	}
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO users(id, created_at) VALUES(?, ?)`, u.ID, u.CreatedAt)
	return u
}

func (d *DB) GetUser(id string) (domain.User, bool) {
	var u domain.User
	err := d.sql.QueryRow(`SELECT id, created_at FROM users WHERE id = ?`, id).Scan(&u.ID, &u.CreatedAt)
	return u, err == nil
}

func (d *DB) PutSession(s domain.Session) domain.Session {
	if s.Token == "" {
		s.Token = domain.NewID()
	}
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO sessions(token, user_id, expires_at) VALUES(?, ?, ?)`, s.Token, s.UserID, s.ExpiresAt)
	return s
}

func (d *DB) GetSession(token string) (domain.Session, bool) {
	var s domain.Session
	err := d.sql.QueryRow(`SELECT token, user_id, expires_at FROM sessions WHERE token = ?`, token).Scan(&s.Token, &s.UserID, &s.ExpiresAt)
	return s, err == nil
}

func (d *DB) DeleteSession(token string) bool {
	res, err := d.sql.Exec(`DELETE FROM sessions WHERE token = ?`, token)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

func (d *DB) PutAuthRequest(r domain.AuthRequest) {
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO auth_requests(state, verifier, intent, user_id, expires_at, redirect) VALUES(?, ?, ?, ?, ?, ?)`,
		r.State, r.Verifier, r.Intent, r.UserID, r.ExpiresAt, r.Redirect)
}

func (d *DB) TakeAuthRequest(state string) (domain.AuthRequest, bool) {
	var r domain.AuthRequest
	err := d.sql.QueryRow(`SELECT state, verifier, intent, user_id, expires_at, redirect FROM auth_requests WHERE state = ?`, state).
		Scan(&r.State, &r.Verifier, &r.Intent, &r.UserID, &r.ExpiresAt, &r.Redirect)
	if err != nil {
		return domain.AuthRequest{}, false
	}
	_, _ = d.sql.Exec(`DELETE FROM auth_requests WHERE state = ?`, state)
	return r, true
}

func (d *DB) ListAccounts(userID string) []domain.GoogleAccount {
	rows, err := d.sql.Query(`SELECT email, user_id, name, picture, access_token, refresh_token, token_expiry, scopes, position FROM accounts WHERE user_id = ? ORDER BY position`, userID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]domain.GoogleAccount, 0)
	for rows.Next() {
		a, err := scanAccount(rows)
		if err == nil {
			out = append(out, a)
		}
	}
	return out
}

func (d *DB) GetAccount(email string) (domain.GoogleAccount, bool) {
	return d.scanAccountQuery(`SELECT email, user_id, name, picture, access_token, refresh_token, token_expiry, scopes, position FROM accounts WHERE email = ?`, email)
}

func (d *DB) GetAccountForUser(userID, email string) (domain.GoogleAccount, bool) {
	return d.scanAccountQuery(`SELECT email, user_id, name, picture, access_token, refresh_token, token_expiry, scopes, position FROM accounts WHERE email = ? AND user_id = ?`, email, userID)
}

func (d *DB) PutAccount(a domain.GoogleAccount) domain.GoogleAccount {
	scopes, _ := json.Marshal(a.Scopes)
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO accounts(email, user_id, name, picture, access_token, refresh_token, token_expiry, scopes, position) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.Email, a.UserID, a.Name, a.Picture, a.AccessToken, a.RefreshToken, a.TokenExpiry, string(scopes), a.Position)
	return a
}

func (d *DB) DeleteAccount(userID, email string) bool {
	res, err := d.sql.Exec(`DELETE FROM accounts WHERE email = ? AND user_id = ?`, email, userID)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

func (d *DB) ReorderAccounts(userID string, emails []string) error {
	tx, err := d.sql.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	seen := make(map[string]bool, len(emails))
	for i, email := range emails {
		res, err := tx.Exec(`UPDATE accounts SET position = ? WHERE email = ? AND user_id = ?`, i, email, userID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return fmt.Errorf("unknown account")
		}
		seen[email] = true
	}
	rows, err := tx.Query(`SELECT email, position FROM accounts WHERE user_id = ?`, userID)
	if err != nil {
		return err
	}
	type rest struct {
		email string
		pos   int
	}
	omitted := make([]rest, 0)
	for rows.Next() {
		var email string
		var pos int
		if err := rows.Scan(&email, &pos); err != nil {
			rows.Close()
			return err
		}
		if !seen[email] {
			omitted = append(omitted, rest{email, pos})
		}
	}
	rows.Close()
	sort.Slice(omitted, func(i, j int) bool { return omitted[i].pos < omitted[j].pos })
	for i, a := range omitted {
		if _, err := tx.Exec(`UPDATE accounts SET position = ? WHERE email = ? AND user_id = ?`, len(emails)+i, a.email, userID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) PutExchange(c domain.ExchangeCode) {
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO exchanges(code, session_token, expires_at) VALUES(?, ?, ?)`, c.Code, c.SessionToken, c.ExpiresAt)
}

func (d *DB) TakeExchange(code string) (domain.ExchangeCode, bool) {
	var c domain.ExchangeCode
	err := d.sql.QueryRow(`SELECT code, session_token, expires_at FROM exchanges WHERE code = ?`, code).
		Scan(&c.Code, &c.SessionToken, &c.ExpiresAt)
	if err != nil {
		return domain.ExchangeCode{}, false
	}
	_, _ = d.sql.Exec(`DELETE FROM exchanges WHERE code = ?`, code)
	return c, true
}

func (d *DB) PurgeExpired(now int64) {
	_, _ = d.sql.Exec(`DELETE FROM sessions WHERE expires_at > 0 AND expires_at < ?`, now)
	_, _ = d.sql.Exec(`DELETE FROM auth_requests WHERE expires_at > 0 AND expires_at < ?`, now)
	_, _ = d.sql.Exec(`DELETE FROM exchanges WHERE expires_at > 0 AND expires_at < ?`, now)
	_, _ = d.sql.Exec(`DELETE FROM open_tokens WHERE expires_at > 0 AND expires_at < ?`, now)
}

func (d *DB) DueReminders(now int64) []domain.Reminder {
	rows, err := d.sql.Query(`SELECT account_id, id, thread_id, fire_at, mode, cancel_on_reply, state FROM reminders WHERE state = 'active' AND fire_at > 0 AND fire_at <= ?`, now)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return scanReminders(rows)
}

func (d *DB) DueOutbox(now int64) []domain.OutboxItem {
	rows, err := d.sql.Query(`SELECT account_id, id, thread_id, send_at, state, raw FROM outbox WHERE (state = 'held' OR state = '') AND send_at > 0 AND send_at <= ?`, now)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return d.openOutbox(scanOutbox(rows))
}

func (d *DB) PendingAutoDrafts() []domain.AutoDraft {
	rows, err := d.sql.Query(`SELECT account_id, thread_id, gmail_draft_id, type, state, model, created_at, updated_at FROM drafts WHERE state = 'pending'`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return scanDrafts(rows)
}

func (d *DB) ListReminders(accountID string) []domain.Reminder {
	rows, err := d.sql.Query(`SELECT account_id, id, thread_id, fire_at, mode, cancel_on_reply, state FROM reminders WHERE account_id = ?`, accountID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return scanReminders(rows)
}

func (d *DB) GetReminder(accountID, id string) (domain.Reminder, bool) {
	var r domain.Reminder
	var cancel int
	err := d.sql.QueryRow(`SELECT account_id, id, thread_id, fire_at, mode, cancel_on_reply, state FROM reminders WHERE account_id = ? AND id = ?`, accountID, id).
		Scan(&r.AccountID, &r.ID, &r.ThreadID, &r.FireAt, &r.Mode, &cancel, &r.State)
	r.CancelOnReply = cancel != 0
	return r, err == nil
}

func (d *DB) PutReminder(r domain.Reminder) domain.Reminder {
	if r.ID == "" {
		r.ID = domain.NewID()
	}
	if r.State == "" {
		r.State = "active"
	}
	cancel := 0
	if r.CancelOnReply {
		cancel = 1
	}
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO reminders(account_id, id, thread_id, fire_at, mode, cancel_on_reply, state) VALUES(?, ?, ?, ?, ?, ?, ?)`,
		r.AccountID, r.ID, r.ThreadID, r.FireAt, r.Mode, cancel, r.State)
	return r
}

func (d *DB) DeleteReminder(accountID, id string) bool {
	res, err := d.sql.Exec(`DELETE FROM reminders WHERE account_id = ? AND id = ?`, accountID, id)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

func (d *DB) ListSnippets(accountID string) []domain.Snippet {
	rows, err := d.sql.Query(`SELECT account_id, id, name, body_html, subject, shared FROM snippets WHERE account_id = ?`, accountID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]domain.Snippet, 0)
	for rows.Next() {
		var s domain.Snippet
		var shared int
		if err := rows.Scan(&s.AccountID, &s.ID, &s.Name, &s.BodyHTML, &s.Subject, &shared); err != nil {
			continue
		}
		body, ok := d.open(s.BodyHTML)
		if !ok {
			continue
		}
		s.BodyHTML = body
		s.Shared = shared != 0
		out = append(out, s)
	}
	return out
}

func (d *DB) GetSnippet(accountID, id string) (domain.Snippet, bool) {
	var s domain.Snippet
	var shared int
	err := d.sql.QueryRow(`SELECT account_id, id, name, body_html, subject, shared FROM snippets WHERE account_id = ? AND id = ?`, accountID, id).
		Scan(&s.AccountID, &s.ID, &s.Name, &s.BodyHTML, &s.Subject, &shared)
	if err != nil {
		return domain.Snippet{}, false
	}
	body, ok := d.open(s.BodyHTML)
	if !ok {
		return domain.Snippet{}, false
	}
	s.BodyHTML = body
	s.Shared = shared != 0
	return s, true
}

func (d *DB) PutSnippet(s domain.Snippet) domain.Snippet {
	if s.ID == "" {
		s.ID = domain.NewID()
	}
	shared := 0
	if s.Shared {
		shared = 1
	}
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO snippets(account_id, id, name, body_html, subject, shared) VALUES(?, ?, ?, ?, ?, ?)`,
		s.AccountID, s.ID, s.Name, d.seal(s.BodyHTML), s.Subject, shared)
	return s
}

func (d *DB) DeleteSnippet(accountID, id string) bool {
	res, err := d.sql.Exec(`DELETE FROM snippets WHERE account_id = ? AND id = ?`, accountID, id)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

func (d *DB) ListAutoDrafts(accountID string) []domain.AutoDraft {
	rows, err := d.sql.Query(`SELECT account_id, thread_id, gmail_draft_id, type, state, model, created_at, updated_at FROM drafts WHERE account_id = ?`, accountID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return scanDrafts(rows)
}

func (d *DB) GetAutoDraft(accountID, threadID string) (domain.AutoDraft, bool) {
	var dft domain.AutoDraft
	err := d.sql.QueryRow(`SELECT account_id, thread_id, gmail_draft_id, type, state, model, created_at, updated_at FROM drafts WHERE account_id = ? AND thread_id = ?`, accountID, threadID).
		Scan(&dft.AccountID, &dft.ThreadID, &dft.GmailDraftID, &dft.Type, &dft.State, &dft.Model, &dft.CreatedAt, &dft.UpdatedAt)
	return dft, err == nil
}

func (d *DB) PutAutoDraft(dft domain.AutoDraft) domain.AutoDraft {
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO drafts(account_id, thread_id, gmail_draft_id, type, state, model, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		dft.AccountID, dft.ThreadID, dft.GmailDraftID, dft.Type, dft.State, dft.Model, dft.CreatedAt, dft.UpdatedAt)
	return dft
}

func (d *DB) GetPersonalization(accountID string) (domain.Personalization, bool) {
	var p domain.Personalization
	err := d.sql.QueryRow(`SELECT account_id, voice, facts, language, scheduling FROM profiles WHERE account_id = ?`, accountID).
		Scan(&p.AccountID, &p.Voice, &p.Facts, &p.Language, &p.Scheduling)
	return p, err == nil
}

func (d *DB) PutPersonalization(p domain.Personalization) domain.Personalization {
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO profiles(account_id, voice, facts, language, scheduling) VALUES(?, ?, ?, ?, ?)`,
		p.AccountID, p.Voice, p.Facts, p.Language, p.Scheduling)
	return p
}

func (d *DB) ListOpens(accountID string, limit int) []domain.Open {
	if limit <= 0 {
		limit = 100
	}
	rows, err := d.sql.Query(`SELECT id, account_id, message_id, thread_id, recipient, user_agent, device, recorded_at FROM opens WHERE account_id = ? ORDER BY recorded_at DESC LIMIT ?`, accountID, limit)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make([]domain.Open, 0)
	for rows.Next() {
		var o domain.Open
		if err := rows.Scan(&o.ID, &o.AccountID, &o.MessageID, &o.ThreadID, &o.Recipient, &o.UserAgent, &o.Device, &o.RecordedAt); err != nil {
			continue
		}
		out = append(out, o)
	}
	return out
}

func (d *DB) PutOpen(o domain.Open) domain.Open {
	if o.ID == "" {
		o.ID = domain.NewID()
	}
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO opens(id, account_id, message_id, thread_id, recipient, user_agent, device, recorded_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		o.ID, o.AccountID, o.MessageID, o.ThreadID, o.Recipient, o.UserAgent, o.Device, o.RecordedAt)
	return o
}

func (d *DB) GetOpenToken(token string) (domain.OpenToken, bool) {
	var t domain.OpenToken
	err := d.sql.QueryRow(`SELECT token, account_id, message_id, thread_id, recipient, target_url, created_at, expires_at FROM open_tokens WHERE token = ?`, token).
		Scan(&t.Token, &t.AccountID, &t.MessageID, &t.ThreadID, &t.Recipient, &t.TargetURL, &t.CreatedAt, &t.ExpiresAt)
	if err != nil {
		return domain.OpenToken{}, false
	}
	if t.ExpiresAt > 0 && t.ExpiresAt < time.Now().Unix() {
		return domain.OpenToken{}, false
	}
	return t, true
}

func (d *DB) PutOpenToken(t domain.OpenToken) {
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO open_tokens(token, account_id, message_id, thread_id, recipient, target_url, created_at, expires_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)`,
		t.Token, t.AccountID, t.MessageID, t.ThreadID, t.Recipient, t.TargetURL, t.CreatedAt, t.ExpiresAt)
}

func (d *DB) ListOutbox(accountID string) []domain.OutboxItem {
	rows, err := d.sql.Query(`SELECT account_id, id, thread_id, send_at, state, raw FROM outbox WHERE account_id = ?`, accountID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	return d.openOutbox(scanOutbox(rows))
}

func (d *DB) GetOutbox(accountID, id string) (domain.OutboxItem, bool) {
	var item domain.OutboxItem
	err := d.sql.QueryRow(`SELECT account_id, id, thread_id, send_at, state, raw FROM outbox WHERE account_id = ? AND id = ?`, accountID, id).
		Scan(&item.AccountID, &item.ID, &item.ThreadID, &item.SendAt, &item.State, &item.Raw)
	if err != nil {
		return domain.OutboxItem{}, false
	}
	raw, ok := d.open(item.Raw)
	if !ok {
		return domain.OutboxItem{}, false
	}
	item.Raw = raw
	return item, true
}

func (d *DB) PutOutbox(item domain.OutboxItem) domain.OutboxItem {
	if item.ID == "" {
		item.ID = domain.NewID()
	}
	if item.State == "" {
		item.State = "held"
	}
	_, _ = d.sql.Exec(`INSERT OR REPLACE INTO outbox(account_id, id, thread_id, send_at, state, raw) VALUES(?, ?, ?, ?, ?, ?)`,
		item.AccountID, item.ID, item.ThreadID, item.SendAt, item.State, d.seal(item.Raw))
	return item
}

func (d *DB) DeleteOutbox(accountID, id string) bool {
	res, err := d.sql.Exec(`DELETE FROM outbox WHERE account_id = ? AND id = ?`, accountID, id)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n > 0
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (d *DB) scanAccountQuery(q string, args ...any) (domain.GoogleAccount, bool) {
	a, err := scanAccount(d.sql.QueryRow(q, args...))
	return a, err == nil
}

func scanAccount(s rowScanner) (domain.GoogleAccount, error) {
	var a domain.GoogleAccount
	var scopes string
	err := s.Scan(&a.Email, &a.UserID, &a.Name, &a.Picture, &a.AccessToken, &a.RefreshToken, &a.TokenExpiry, &scopes, &a.Position)
	if err != nil {
		return domain.GoogleAccount{}, err
	}
	if scopes != "" {
		_ = json.Unmarshal([]byte(scopes), &a.Scopes)
	}
	return a, nil
}

func scanReminders(rows *sql.Rows) []domain.Reminder {
	out := make([]domain.Reminder, 0)
	for rows.Next() {
		var r domain.Reminder
		var cancel int
		if err := rows.Scan(&r.AccountID, &r.ID, &r.ThreadID, &r.FireAt, &r.Mode, &cancel, &r.State); err != nil {
			continue
		}
		r.CancelOnReply = cancel != 0
		out = append(out, r)
	}
	return out
}

func scanDrafts(rows *sql.Rows) []domain.AutoDraft {
	out := make([]domain.AutoDraft, 0)
	for rows.Next() {
		var dft domain.AutoDraft
		if err := rows.Scan(&dft.AccountID, &dft.ThreadID, &dft.GmailDraftID, &dft.Type, &dft.State, &dft.Model, &dft.CreatedAt, &dft.UpdatedAt); err != nil {
			continue
		}
		out = append(out, dft)
	}
	return out
}

func (d *DB) openOutbox(items []domain.OutboxItem) []domain.OutboxItem {
	out := make([]domain.OutboxItem, 0, len(items))
	for _, item := range items {
		raw, ok := d.open(item.Raw)
		if !ok {
			continue
		}
		item.Raw = raw
		out = append(out, item)
	}
	return out
}

func scanOutbox(rows *sql.Rows) []domain.OutboxItem {
	out := make([]domain.OutboxItem, 0)
	for rows.Next() {
		var item domain.OutboxItem
		if err := rows.Scan(&item.AccountID, &item.ID, &item.ThreadID, &item.SendAt, &item.State, &item.Raw); err != nil {
			continue
		}
		out = append(out, item)
	}
	return out
}
