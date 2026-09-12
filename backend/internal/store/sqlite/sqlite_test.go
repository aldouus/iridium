package sqlite

import (
	"path/filepath"
	"testing"
	"time"

	"mail/internal/domain"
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

	db.PutAuthRequest(domain.AuthRequest{State: "st", Verifier: "v", Intent: "login", ReturnTo: "http://127.0.0.1:9/callback", ExpiresAt: time.Now().Add(time.Minute).Unix()})
	req, ok := db.TakeAuthRequest("st")
	if !ok || req.ReturnTo != "http://127.0.0.1:9/callback" {
		t.Fatalf("auth request %+v %v", req, ok)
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
