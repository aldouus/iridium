package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"mail/internal/auth"
	"mail/internal/config"
	"mail/internal/domain"
	"mail/internal/gmail"
	"mail/internal/realtime"
	"mail/internal/store/memory"
)

type fakeMail struct {
	threads  []gmail.Thread
	listed   string
	token    string
	modified string
	sent     gmail.SendRequest
}

func (f *fakeMail) ListThreads(_ context.Context, token, split string) ([]gmail.Thread, error) {
	f.token, f.listed = token, split
	return f.threads, nil
}

func (f *fakeMail) GetThread(_ context.Context, token, id string) (gmail.Thread, error) {
	f.token = token
	for _, th := range f.threads {
		if th.ID == id {
			return th, nil
		}
	}
	return gmail.Thread{ID: id}, nil
}

func (f *fakeMail) ModifyThread(_ context.Context, token, id, action string) error {
	f.token = token
	f.modified = id + ":" + action
	return nil
}

func (f *fakeMail) SendMail(_ context.Context, token string, req gmail.SendRequest) error {
	f.token = token
	f.sent = req
	return nil
}

func testServer(t *testing.T) (*Server, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	st := memory.New()
	svc := auth.New(st, &auth.FakeGoogle{}, "http://app.test")
	s := New(config.Config{AppOrigin: "http://app.test", AllowAnyOrigin: true, PubSubOpen: true}, st, realtime.NewHub(), svc)
	return s, seedSession(s, "a@x.com")
}

func seedSession(s *Server, email string) string {
	u := s.Store.PutUser(domain.User{CreatedAt: time.Now().UnixMilli()})
	s.Store.PutAccount(domain.GoogleAccount{UserID: u.ID, Email: email, Name: "A", Position: 0})
	sess := s.Store.PutSession(domain.Session{
		Token:     domain.NewID(),
		UserID:    u.ID,
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	return sess.Token
}

func authed(req *http.Request, token, account string) *http.Request {
	req.Header.Set("Authorization", "Bearer "+token)
	if account != "" {
		req.Header.Set("X-Account-Id", account)
	}
	return req
}

func TestCreateAndListReminder(t *testing.T) {
	s, token := testServer(t)
	body, _ := json.Marshal(reminderRequest{ThreadID: "t1", FireAt: 99})
	req := authed(httptest.NewRequest(http.MethodPost, "/v1/reminders", bytes.NewReader(body)), token, "a@x.com")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", w.Code, w.Body.String())
	}

	req = authed(httptest.NewRequest(http.MethodGet, "/v1/reminders", nil), token, "a@x.com")
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list %d", w.Code)
	}
}

func TestQueryTokenOnlyWorksOnWebsocket(t *testing.T) {
	s, token := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/v1/reminders?token="+token, nil)
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("query token on rest %d", w.Code)
	}
}

func TestLogoutWithoutAccount(t *testing.T) {
	s, token := testServer(t)
	user := mustUser(t, s, token)
	s.Auth.Disconnect(user, "a@x.com")
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/logout", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("logout %d", w.Code)
	}
	if _, ok := s.Auth.Session(token); ok {
		t.Fatal("session survived logout")
	}
}

func TestRejectsMissingAuth(t *testing.T) {
	s, _ := testServer(t)
	req := httptest.NewRequest(http.MethodGet, "/v1/reminders", nil)
	req.Header.Set("X-Account-Id", "a@x.com")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", w.Code)
	}
}

func TestRejectsUnconnectedAccount(t *testing.T) {
	s, token := testServer(t)
	req := authed(httptest.NewRequest(http.MethodGet, "/v1/reminders", nil), token, "other@x.com")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestOAuthLoginAndAddAccount(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := memory.New()
	fake := &auth.FakeGoogle{Profiles: []auth.Profile{
		{Email: "work@x.com", Name: "Work"},
		{Email: "home@x.com", Name: "Home"},
	}}
	svc := auth.New(st, fake, "http://app.test")
	s := New(config.Config{AppOrigin: "http://app.test", AllowAnyOrigin: true, PubSubOpen: true}, st, realtime.NewHub(), svc)

	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google", nil))
	if w.Code != http.StatusFound {
		t.Fatalf("start %d", w.Code)
	}
	loc := w.Header().Get("Location")
	state := mustQuery(t, loc, "state")

	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback?code=x&state="+state, nil))
	if w.Code != http.StatusFound {
		t.Fatalf("callback %d: %s", w.Code, w.Body.String())
	}
	token := exchangeToken(t, s, mustQuery(t, w.Header().Get("Location"), "code"))

	req := authed(httptest.NewRequest(http.MethodGet, "/v1/accounts", nil), token, "")
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("accounts %d: %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	add := httptest.NewRequest(http.MethodGet, "/v1/auth/google?intent=add", nil)
	add.Header.Set("Authorization", "Bearer "+token)
	s.Engine().ServeHTTP(w, add)
	if w.Code != http.StatusFound {
		t.Fatalf("add start %d: %s", w.Code, w.Body.String())
	}
	state = mustQuery(t, w.Header().Get("Location"), "state")
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback?code=x&state="+state, nil))
	if w.Code != http.StatusFound {
		t.Fatalf("add callback %d: %s", w.Code, w.Body.String())
	}
	token = exchangeToken(t, s, mustQuery(t, w.Header().Get("Location"), "code"))

	req = authed(httptest.NewRequest(http.MethodGet, "/v1/me", nil), token, "")
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("me %d: %s", w.Code, w.Body.String())
	}
	var me struct {
		Accounts []accountView `json:"accounts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if len(me.Accounts) != 2 {
		t.Fatalf("want 2 accounts, got %+v", me.Accounts)
	}
}

func TestPubSubPublishesHistory(t *testing.T) {
	s, _ := testServer(t)
	ch, unsub := s.Hub.Subscribe("me@x.com")
	defer unsub()

	payload, _ := json.Marshal(gmailNotify{EmailAddress: "me@x.com", HistoryID: 42})
	req := httptest.NewRequest(http.MethodPost, "/gmail/pubsub", bytes.NewReader(payload))
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("pubsub %d: %s", w.Code, w.Body.String())
	}

	ev := <-ch
	if ev.Type != domain.EventMailHistory {
		t.Fatalf("type %s", ev.Type)
	}
}

func TestTrackingPixelRecordsOpen(t *testing.T) {
	s, _ := testServer(t)
	s.Store.PutOpenToken(domain.OpenToken{
		Token:     "abc",
		AccountID: "me@x.com",
		MessageID: "m1",
		ThreadID:  "t1",
	})
	ch, unsub := s.Hub.Subscribe("me@x.com")
	defer unsub()

	req := httptest.NewRequest(http.MethodGet, "/o/abc", nil)
	req.Header.Set("User-Agent", "iPhone")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/gif" {
		t.Fatalf("pixel %d %s", w.Code, w.Header().Get("Content-Type"))
	}

	ev := <-ch
	if ev.Type != domain.EventOpenRecorded {
		t.Fatalf("type %s", ev.Type)
	}
	opens := s.Store.ListOpens("me@x.com", 10)
	if len(opens) != 1 || opens[0].Device != "phone" {
		t.Fatalf("opens %+v", opens)
	}
}

func TestPubSubRequiresToken(t *testing.T) {
	s, _ := testServer(t)
	s.Cfg.PubSubOpen = false
	s.Cfg.PubSubToken = "secret"
	req := httptest.NewRequest(http.MethodPost, "/gmail/pubsub", bytes.NewReader([]byte(`{"emailAddress":"me@x.com","historyId":1}`)))
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("open pubsub %d", w.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/gmail/pubsub?token=secret", bytes.NewReader([]byte(`{"emailAddress":"me@x.com","historyId":1}`)))
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("authed pubsub %d", w.Code)
	}
}

func TestOAuthNextRedirectsToLoopback(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := memory.New()
	svc := auth.New(st, &auth.FakeGoogle{Profiles: []auth.Profile{{Email: "a@x.com"}}}, "http://app.test")
	s := New(config.Config{AppOrigin: "http://app.test", AllowAnyOrigin: true}, st, realtime.NewHub(), svc)

	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google?next="+url.QueryEscape("http://127.0.0.1:9999/callback"), nil))
	if w.Code != http.StatusFound {
		t.Fatalf("start %d", w.Code)
	}
	state := mustQuery(t, w.Header().Get("Location"), "state")
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback?code=x&state="+state, nil))
	if w.Code != http.StatusFound {
		t.Fatalf("callback %d", w.Code)
	}
	loc := w.Header().Get("Location")
	if !strings.HasPrefix(loc, "http://127.0.0.1:9999/callback?") {
		t.Fatalf("location %s", loc)
	}
	if mustQuery(t, loc, "code") == "" {
		t.Fatal("missing code")
	}
}

func TestOAuthNextRejectsOpenRedirect(t *testing.T) {
	s, _ := testServer(t)
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google?next=https://evil.example/x", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d", w.Code)
	}
}

func TestMailListModifySend(t *testing.T) {
	s, token := testServer(t)
	fake := &fakeMail{threads: []gmail.Thread{{ID: "t1", Subject: "Notes", Sender: "Ada", Split: "important"}}}
	s.Mail = fake

	req := authed(httptest.NewRequest(http.MethodGet, "/v1/mail/threads?split=important", nil), token, "a@x.com")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("list %d %s", w.Code, w.Body.String())
	}
	var out struct {
		Threads []gmail.Thread `json:"threads"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Threads) != 1 || out.Threads[0].Subject != "Notes" {
		t.Fatalf("list body %s", w.Body.String())
	}
	if fake.listed != "important" || fake.token == "" {
		t.Fatalf("mailbox %+v", fake)
	}

	body, _ := json.Marshal(modifyMailRequest{Action: "done"})
	req = authed(httptest.NewRequest(http.MethodPost, "/v1/mail/threads/t1/modify", bytes.NewReader(body)), token, "a@x.com")
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("modify %d %s", w.Code, w.Body.String())
	}
	if fake.modified != "t1:done" {
		t.Fatalf("modified %s", fake.modified)
	}

	send, _ := json.Marshal(gmail.SendRequest{ThreadID: "t1", To: "ada@x.com", Subject: "Re: Notes", Body: "ok"})
	req = authed(httptest.NewRequest(http.MethodPost, "/v1/mail/send", bytes.NewReader(send)), token, "a@x.com")
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("send %d %s", w.Code, w.Body.String())
	}
	if fake.sent.Body != "ok" || fake.sent.To != "ada@x.com" {
		t.Fatalf("sent %+v", fake.sent)
	}
}

func TestMailRequiresAuth(t *testing.T) {
	s, _ := testServer(t)
	s.Mail = &fakeMail{}
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/mail/threads", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("got %d", w.Code)
	}
}

func TestOAuthErrorRedirectsToApp(t *testing.T) {
	s, _ := testServer(t)
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google/callback?error=access_denied", nil))
	if w.Code != http.StatusFound {
		t.Fatalf("code %d", w.Code)
	}
	if mustQuery(t, w.Header().Get("Location"), "error") != "access_denied" {
		t.Fatalf("location %s", w.Header().Get("Location"))
	}
}

func TestLinkRedirectRecordsOpen(t *testing.T) {
	s, _ := testServer(t)
	s.Store.PutOpenToken(domain.OpenToken{
		Token:     "lnk",
		AccountID: "me@x.com",
		MessageID: "m1",
		ThreadID:  "t1",
		TargetURL: "https://example.com/doc",
		ExpiresAt: time.Now().Add(time.Hour).Unix(),
	})
	ch, unsub := s.Hub.Subscribe("me@x.com")
	defer unsub()

	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/c/lnk", nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "https://example.com/doc" {
		t.Fatalf("redirect %d %s", w.Code, w.Header().Get("Location"))
	}
	ev := <-ch
	if ev.Type != domain.EventOpenRecorded {
		t.Fatalf("type %s", ev.Type)
	}
}

func TestExpiredPixelDoesNotRecord(t *testing.T) {
	s, _ := testServer(t)
	s.Store.PutOpenToken(domain.OpenToken{
		Token:     "old",
		AccountID: "me@x.com",
		MessageID: "m1",
		ExpiresAt: time.Now().Add(-time.Hour).Unix(),
	})
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/o/old", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("pixel %d", w.Code)
	}
	if n := len(s.Store.ListOpens("me@x.com", 10)); n != 0 {
		t.Fatalf("recorded %d opens", n)
	}
}

func TestPartialReorderKeepsOmitted(t *testing.T) {
	s, token := testServer(t)
	user := mustUser(t, s, token)
	s.Store.PutAccount(domain.GoogleAccount{UserID: user, Email: "b@x.com", Position: 1})
	s.Store.PutAccount(domain.GoogleAccount{UserID: user, Email: "c@x.com", Position: 2})
	body, _ := json.Marshal(reorderRequest{Emails: []string{"c@x.com"}})
	req := authed(httptest.NewRequest(http.MethodPut, "/v1/accounts/order", bytes.NewReader(body)), token, "a@x.com")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("reorder %d: %s", w.Code, w.Body.String())
	}
	accs := s.Auth.Accounts(user)
	if len(accs) != 3 || accs[0].Email != "c@x.com" {
		t.Fatalf("order %+v", accs)
	}
}

func exchangeToken(t *testing.T, s *Server, code string) string {
	t.Helper()
	body, _ := json.Marshal(exchangeRequest{Code: code})
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/exchange", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("exchange %d: %s", w.Code, w.Body.String())
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || out.Token == "" {
		t.Fatalf("exchange body %s", w.Body.String())
	}
	return out.Token
}

func mustUser(t *testing.T, s *Server, token string) string {
	t.Helper()
	sess, ok := s.Auth.Session(token)
	if !ok {
		t.Fatal("session")
	}
	return sess.UserID
}

func mustQuery(t *testing.T, raw, key string) string {
	t.Helper()
	u, err := http.NewRequest(http.MethodGet, raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	v := u.URL.Query().Get(key)
	if v == "" {
		t.Fatalf("missing %s in %s", key, raw)
	}
	return v
}
