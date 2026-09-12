package auth

import (
	"context"
	"net/url"
	"testing"
	"time"

	"mail/internal/domain"
	"mail/internal/secret"
	"mail/internal/store/memory"
)

func TestLoginThenAddSecondAccount(t *testing.T) {
	st := memory.New()
	svc := New(st, &FakeGoogle{Profiles: []Profile{
		{Email: "work@x.com", Name: "Work"},
		{Email: "home@x.com", Name: "Home"},
	}}, "http://app.test")

	authURL, err := svc.Start(IntentLogin, "")
	if err != nil {
		t.Fatal(err)
	}
	sess, user, err := svc.Finish(context.Background(), mustState(t, authURL), "code")
	if err != nil {
		t.Fatal(err)
	}
	if sess.Token == "" || user.ID == "" {
		t.Fatalf("session %+v user %+v", sess, user)
	}
	if n := len(svc.Accounts(user.ID)); n != 1 {
		t.Fatalf("accounts after login: %d", n)
	}

	authURL, err = svc.Start(IntentAdd, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, user2, err := svc.Finish(context.Background(), mustState(t, authURL), "code")
	if err != nil {
		t.Fatal(err)
	}
	if user2.ID != user.ID {
		t.Fatal("add created a new user")
	}
	if n := len(svc.Accounts(user.ID)); n != 2 {
		t.Fatalf("want 2 accounts, got %d", n)
	}
	if !svc.Owns(user.ID, "home@x.com") || !svc.Owns(user.ID, "work@x.com") {
		t.Fatal("missing connected account")
	}
}

func TestCannotAddAccountOwnedBySomeoneElse(t *testing.T) {
	st := memory.New()
	svc := New(st, &FakeGoogle{Profiles: []Profile{
		{Email: "shared@x.com"},
		{Email: "shared@x.com"},
	}}, "")

	authURL, _ := svc.Start(IntentLogin, "")
	_, userA, err := svc.Finish(context.Background(), mustState(t, authURL), "code")
	if err != nil {
		t.Fatal(err)
	}

	userB := st.PutUser(domain.User{CreatedAt: time.Now().UnixMilli()})
	authURL, _ = svc.Start(IntentAdd, userB.ID)
	if _, _, err := svc.Finish(context.Background(), mustState(t, authURL), "code"); err == nil {
		t.Fatal("expected error attaching someone else's account")
	}
	if !svc.Owns(userA.ID, "shared@x.com") {
		t.Fatal("original owner lost account")
	}
}

func TestAddRequiresExistingUser(t *testing.T) {
	svc := New(memory.New(), &FakeGoogle{}, "")
	if _, err := svc.Start(IntentAdd, ""); err == nil {
		t.Fatal("expected error")
	}
}

func TestExpiredSessionIsDeleted(t *testing.T) {
	st := memory.New()
	svc := New(st, &FakeGoogle{}, "")
	sess := st.PutSession(domain.Session{
		Token:     "old",
		UserID:    "u",
		ExpiresAt: time.Now().Add(-time.Minute).Unix(),
	})
	if _, ok := svc.Session(sess.Token); ok {
		t.Fatal("expired session accepted")
	}
	if _, ok := st.GetSession(sess.Token); ok {
		t.Fatal("expired session left in store")
	}
}

func TestReorderKeepsOmittedAccounts(t *testing.T) {
	st := memory.New()
	u := st.PutUser(domain.User{CreatedAt: 1})
	st.PutAccount(domain.GoogleAccount{UserID: u.ID, Email: "a@x.com", Position: 0})
	st.PutAccount(domain.GoogleAccount{UserID: u.ID, Email: "b@x.com", Position: 1})
	st.PutAccount(domain.GoogleAccount{UserID: u.ID, Email: "c@x.com", Position: 2})
	svc := New(st, &FakeGoogle{}, "")
	if err := svc.Reorder(u.ID, []string{"c@x.com"}); err != nil {
		t.Fatal(err)
	}
	got := svc.Accounts(u.ID)
	if len(got) != 3 || got[0].Email != "c@x.com" || got[1].Email != "a@x.com" || got[2].Email != "b@x.com" {
		t.Fatalf("%+v", got)
	}
}

func TestStartRejectsOpenRedirect(t *testing.T) {
	svc := New(memory.New(), &FakeGoogle{}, "http://app.test")
	if _, err := svc.StartAt(IntentLogin, "", "https://evil.example/steal"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := svc.StartAt(IntentLogin, "", "http://evil.example/steal"); err == nil {
		t.Fatal("expected error")
	}
}

func TestStartAcceptsLoopbackReturn(t *testing.T) {
	st := memory.New()
	svc := New(st, &FakeGoogle{Profiles: []Profile{{Email: "a@x.com"}}}, "http://app.test")
	url, err := svc.StartAt(IntentLogin, "", "http://127.0.0.1:9999/callback?x=1")
	if err != nil {
		t.Fatal(err)
	}
	_, _, returnTo, err := svc.FinishAt(context.Background(), mustState(t, url), "code")
	if err != nil {
		t.Fatal(err)
	}
	if returnTo != "http://127.0.0.1:9999/callback" {
		t.Fatalf("returnTo %s", returnTo)
	}
}

func TestTokenRoundTripWithBox(t *testing.T) {
	st := memory.New()
	box, err := secret.New("test-key")
	if err != nil {
		t.Fatal(err)
	}
	svc := New(st, &FakeGoogle{Profiles: []Profile{{Email: "a@x.com"}}}, "")
	svc.Box = box
	url, err := svc.Start(IntentLogin, "")
	if err != nil {
		t.Fatal(err)
	}
	_, user, err := svc.Finish(context.Background(), mustState(t, url), "code")
	if err != nil {
		t.Fatal(err)
	}
	acc, ok := st.GetAccount("a@x.com")
	if !ok || acc.AccessToken == "access-a@x.com" || acc.AccessToken[:4] != "enc:" {
		t.Fatalf("stored token %+v", acc)
	}
	tok, err := svc.Token(context.Background(), user.ID, "a@x.com")
	if err != nil || tok.AccessToken != "refreshed" {
		t.Fatalf("token %v %+v", err, tok)
	}
}

func mustState(t *testing.T, raw string) string {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	state := u.Query().Get("state")
	if state == "" {
		t.Fatalf("no state in %s", raw)
	}
	return state
}
