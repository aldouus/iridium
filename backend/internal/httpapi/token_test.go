package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"mail/internal/auth"
	"mail/internal/config"
	"mail/internal/realtime"
	"mail/internal/store/memory"
)

func TestLoopbackRedirectReceivesExchangeCode(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := memory.New()
	svc := auth.New(st, &auth.FakeGoogle{Profiles: []auth.Profile{{Email: "a@x.com", Name: "A"}}}, "http://app.test")
	s := New(config.Config{AppOrigin: "http://app.test"}, st, realtime.NewHub(), svc)

	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google?redirect=http://127.0.0.1:9/callback", nil))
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
	if !strings.HasPrefix(loc, "http://127.0.0.1:9/callback?") || !strings.Contains(loc, "code=") {
		t.Fatalf("location %s", loc)
	}
}

func TestRejectsOffBoxRedirect(t *testing.T) {
	gin.SetMode(gin.TestMode)
	st := memory.New()
	svc := auth.New(st, &auth.FakeGoogle{}, "http://app.test")
	s := New(config.Config{AppOrigin: "http://app.test"}, st, realtime.NewHub(), svc)
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/v1/auth/google?redirect=https://evil.test/steal", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s", w.Code, w.Body.String())
	}
}

func TestAccessTokenOmitsRefresh(t *testing.T) {
	s, token := testServer(t)
	acc, ok := s.Store.GetAccount("a@x.com")
	if !ok {
		t.Fatal("missing account")
	}
	acc.AccessToken = "access-secret"
	acc.RefreshToken = "refresh-secret"
	s.Store.PutAccount(acc)

	req := authed(httptest.NewRequest(http.MethodGet, "/v1/token", nil), token, "a@x.com")
	w := httptest.NewRecorder()
	s.Engine().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("token %d %s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	if strings.Contains(body, "refresh-secret") || !strings.Contains(body, "refreshed") {
		t.Fatalf("body %s", body)
	}
}

type countingWatch struct {
	n      int
	access string
	topic  string
}

func (w *countingWatch) Watch(_ context.Context, access, topic string) error {
	w.n++
	w.access = access
	w.topic = topic
	return nil
}

func TestWatchUsesTopicOnce(t *testing.T) {
	s, token := testServer(t)
	s.Cfg.PubSubTopic = "projects/p/topics/gmail"
	w := &countingWatch{}
	s.Watch = w
	for i := 0; i < 2; i++ {
		req := authed(httptest.NewRequest(http.MethodGet, "/v1/token", nil), token, "a@x.com")
		rec := httptest.NewRecorder()
		s.Engine().ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("token %d %s", rec.Code, rec.Body.String())
		}
	}
	if w.n != 1 || w.topic != "projects/p/topics/gmail" || w.access != "refreshed" {
		t.Fatalf("watch %+v", w)
	}
}
