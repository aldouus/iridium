package sqlite

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mail/internal/domain"
	"mail/internal/secret"
)

func TestSQLiteRoundTrip(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	u := db.PutUser(domain.User{CreatedAt: 1})
	sess := db.PutSession(domain.Session{UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour).Unix()})
	if got, ok := db.GetSession(sess.Token); !ok || got.UserID != u.ID {
		t.Fatalf("session %+v", got)
	}

	db.PutAccount(domain.GoogleAccount{UserID: u.ID, Email: "a@x.com", Name: "A", AccessToken: "tok", Position: 0})
	db.PutAccount(domain.GoogleAccount{UserID: u.ID, Email: "b@x.com", Name: "B", Position: 1})
	if err := db.ReorderAccounts(u.ID, []string{"b@x.com"}); err != nil {
		t.Fatal(err)
	}
	accs := db.ListAccounts(u.ID)
	if len(accs) != 2 || accs[0].Email != "b@x.com" || accs[1].Email != "a@x.com" {
		t.Fatalf("reorder %+v", accs)
	}

	r := db.PutReminder(domain.Reminder{AccountID: "a@x.com", ThreadID: "t", FireAt: 1})
	due := db.DueReminders(2)
	if len(due) != 1 || due[0].ID != r.ID {
		t.Fatalf("due %+v", due)
	}

	db.PutOpenToken(domain.OpenToken{Token: "old", AccountID: "a@x.com", ExpiresAt: 1})
	db.PurgeExpired(10)
	if _, ok := db.GetOpenToken("old"); ok {
		t.Fatal("expired token survived")
	}
	if _, ok := db.GetSession(sess.Token); !ok {
		t.Fatal("live session purged")
	}
}

func TestSnippetAndOutboxAreSealed(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "mail.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	box, err := secret.New("test-key")
	if err != nil {
		t.Fatal(err)
	}
	db.SetSealer(box)

	db.PutSnippet(domain.Snippet{AccountID: "a@x.com", ID: "s1", Name: "hi", BodyHTML: "<p>secret body</p>"})
	db.PutOutbox(domain.OutboxItem{AccountID: "a@x.com", ID: "o1", ThreadID: "t", SendAt: 1, Raw: "MIME secret"})

	var body, raw string
	if err := db.sql.QueryRow(`SELECT body_html FROM snippets WHERE id = ?`, "s1").Scan(&body); err != nil {
		t.Fatal(err)
	}
	if err := db.sql.QueryRow(`SELECT raw FROM outbox WHERE id = ?`, "o1").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if !secret.Sealed(body) || strings.Contains(body, "secret body") {
		t.Fatalf("snippet stored as %q", body)
	}
	if !secret.Sealed(raw) || strings.Contains(raw, "MIME secret") {
		t.Fatalf("outbox stored as %q", raw)
	}
	got, ok := db.GetSnippet("a@x.com", "s1")
	if !ok || got.BodyHTML != "<p>secret body</p>" {
		t.Fatalf("snippet read %+v %v", got, ok)
	}
	item, ok := db.GetOutbox("a@x.com", "o1")
	if !ok || item.Raw != "MIME secret" {
		t.Fatalf("outbox read %+v %v", item, ok)
	}

	if _, err := db.sql.Exec(`INSERT INTO snippets(account_id, id, name, body_html, subject, shared) VALUES('a@x.com', 's2', 'old', '<p>legacy</p>', '', 0)`); err != nil {
		t.Fatal(err)
	}
	if err := db.SealMail(); err != nil {
		t.Fatal(err)
	}
	if err := db.sql.QueryRow(`SELECT body_html FROM snippets WHERE id = ?`, "s2").Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !secret.Sealed(body) || strings.Contains(body, "legacy") {
		t.Fatalf("legacy snippet stored as %q", body)
	}
	got, ok = db.GetSnippet("a@x.com", "s2")
	if !ok || got.BodyHTML != "<p>legacy</p>" {
		t.Fatalf("legacy read %+v %v", got, ok)
	}
}

func TestMemoryStyleExchange(t *testing.T) {
	db, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.PutExchange(domain.ExchangeCode{Code: "c", SessionToken: "s", ExpiresAt: time.Now().Add(time.Minute).Unix()})
	got, ok := db.TakeExchange("c")
	if !ok || got.SessionToken != "s" {
		t.Fatalf("%+v %v", got, ok)
	}
	if _, ok := db.TakeExchange("c"); ok {
		t.Fatal("exchange reused")
	}
}
