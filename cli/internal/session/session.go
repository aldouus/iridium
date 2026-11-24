package session

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"iridium/internal/config"
	"iridium/internal/mail"
)

// Session is the Iridium login. The Google refresh token stays on the backend.
type Session struct {
	Backend  string   `json:"backend"`
	Token    string   `json:"token"`
	Account  string   `json:"account"`
	Accounts []string `json:"accounts"`

	mu     sync.Mutex
	access string
	exp    time.Time
	http   *http.Client
}

func Load() (*Session, error) {
	raw, err := os.ReadFile(config.SessionPath())
	if err != nil {
		return nil, err
	}
	var s Session
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	if s.Token == "" || s.Backend == "" {
		return nil, fmt.Errorf("session is incomplete")
	}
	s.http = &http.Client{Timeout: 20 * time.Second}
	return &s, nil
}

func (s *Session) Save() error {
	if err := config.EnsureDir(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(config.SessionPath(), raw, 0o600)
}

// Login opens the backend's Google flow and stores only the Iridium session.
func Login(ctx context.Context, base string) (*Session, error) {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return nil, fmt.Errorf("backend url is required")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", port)
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if e := r.URL.Query().Get("error"); e != "" {
			errCh <- fmt.Errorf("%s", e)
			fmt.Fprint(w, "auth failed — return to iridium")
			return
		}
		codeCh <- r.URL.Query().Get("code")
		fmt.Fprint(w, "signed in — return to iridium")
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Shutdown(context.Background())

	authURL := base + "/v1/auth/google?redirect=" + url.QueryEscape(redirect)
	if err := openBrowser(authURL); err != nil {
		return nil, err
	}
	var code string
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case err := <-errCh:
		return nil, err
	case code = <-codeCh:
	}
	s, err := Exchange(ctx, base, code)
	if err != nil {
		return nil, err
	}
	if err := s.Save(); err != nil {
		return nil, err
	}
	return s, nil
}

func Exchange(ctx context.Context, base, code string) (*Session, error) {
	s := &Session{Backend: strings.TrimRight(base, "/"), http: &http.Client{Timeout: 20 * time.Second}}
	var out struct {
		Token string `json:"token"`
	}
	if err := s.post(ctx, "/v1/auth/exchange", map[string]string{"code": code}, &out); err != nil {
		return nil, err
	}
	if out.Token == "" {
		return nil, fmt.Errorf("empty session")
	}
	s.Token = out.Token
	if err := s.RefreshAccounts(ctx); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Session) RefreshAccounts(ctx context.Context) error {
	var me struct {
		Account  string `json:"account"`
		Accounts []struct {
			Email string `json:"email"`
		} `json:"accounts"`
	}
	if err := s.get(ctx, "/v1/me", &me); err != nil {
		return err
	}
	s.Accounts = s.Accounts[:0]
	for _, a := range me.Accounts {
		if a.Email != "" {
			s.Accounts = append(s.Accounts, a.Email)
		}
	}
	if s.Account == "" {
		s.Account = me.Account
	}
	if s.Account == "" && len(s.Accounts) > 0 {
		s.Account = s.Accounts[0]
	}
	return nil
}

func (s *Session) Access(ctx context.Context) (string, error) {
	s.mu.Lock()
	if s.access != "" && time.Now().Add(time.Minute).Before(s.exp) {
		tok := s.access
		s.mu.Unlock()
		return tok, nil
	}
	s.mu.Unlock()
	var out struct {
		Access    string `json:"access_token"`
		ExpiresAt int64  `json:"expires_at"`
	}
	if err := s.get(ctx, "/v1/token", &out); err != nil {
		return "", err
	}
	if out.Access == "" {
		return "", fmt.Errorf("empty access token")
	}
	s.mu.Lock()
	s.access = out.Access
	s.exp = time.Unix(out.ExpiresAt, 0)
	s.mu.Unlock()
	return out.Access, nil
}

// ForgetAccess drops the cached Gmail token so the next sync is for the current account.
func (s *Session) ForgetAccess() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.access = ""
	s.exp = time.Time{}
	s.mu.Unlock()
}

func (s *Session) Remind(ctx context.Context, threadID string, at time.Time) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	err := s.post(ctx, "/v1/reminders", map[string]any{
		"thread_id":       threadID,
		"fire_at":         at.Unix(),
		"mode":            "snooze",
		"cancel_on_reply": true,
	}, &out)
	return out.ID, err
}

func (s *Session) CancelRemind(ctx context.Context, id string) error {
	if id == "" {
		return nil
	}
	return s.do(ctx, http.MethodDelete, "/v1/reminders/"+url.PathEscape(id), nil, nil)
}

func (s *Session) Schedule(ctx context.Context, threadID string, at time.Time, raw []byte) error {
	if threadID == "" {
		threadID = "new"
	}
	return s.post(ctx, "/v1/outbox", map[string]any{
		"thread_id": threadID,
		"send_at":   at.Unix(),
		"raw":       string(raw),
	}, nil)
}

func (s *Session) Track(ctx context.Context, messageID, threadID, recipient, target string) (pixel, link string, err error) {
	if messageID == "" {
		messageID = threadID
	}
	if messageID == "" {
		messageID = "new"
	}
	body := map[string]string{
		"message_id": messageID,
		"thread_id":  threadID,
		"recipient":  recipient,
	}
	if target != "" {
		body["target_url"] = target
	}
	var out struct {
		PixelPath string `json:"pixel_path"`
		LinkPath  string `json:"link_path"`
	}
	if err := s.post(ctx, "/v1/opens/tokens", body, &out); err != nil {
		return "", "", err
	}
	base := strings.TrimRight(s.Backend, "/")
	if out.PixelPath != "" {
		pixel = base + out.PixelPath
	}
	if target != "" && out.LinkPath != "" {
		link = base + out.LinkPath
	}
	return pixel, link, nil
}

func (s *Session) Snippets(ctx context.Context) ([]mail.Snippet, error) {
	var out struct {
		Snippets []struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			BodyHTML string `json:"body_html"`
		} `json:"snippets"`
	}
	if err := s.get(ctx, "/v1/snippets", &out); err != nil {
		return nil, err
	}
	got := make([]mail.Snippet, 0, len(out.Snippets))
	for _, sn := range out.Snippets {
		got = append(got, mail.Snippet{ID: sn.ID, Name: sn.Name, Body: sn.BodyHTML})
	}
	return got, nil
}

func (s *Session) SaveSnippet(ctx context.Context, name, body string) error {
	return s.post(ctx, "/v1/snippets", map[string]string{
		"name":      name,
		"body_html": body,
	}, nil)
}

func (s *Session) AutoDraft(ctx context.Context, threadID string) error {
	return s.post(ctx, "/v1/auto-drafts/refresh", map[string]string{
		"thread_id": threadID,
		"type":      "response",
	}, nil)
}

func (s *Session) AddAccount(ctx context.Context) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	redirect := fmt.Sprintf("http://127.0.0.1:%d/callback", ln.Addr().(*net.TCPAddr).Port)
	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if e := r.URL.Query().Get("error"); e != "" {
			errCh <- fmt.Errorf("%s", e)
			fmt.Fprint(w, "auth failed — return to iridium")
			return
		}
		codeCh <- r.URL.Query().Get("code")
		fmt.Fprint(w, "account added — return to iridium")
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Shutdown(context.Background())
	authURL := s.Backend + "/v1/auth/google?intent=add&redirect=" + url.QueryEscape(redirect)
	if err := openBrowser(authURL); err != nil {
		return err
	}
	var code string
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errCh:
		return err
	case code = <-codeCh:
	}
	next, err := Exchange(ctx, s.Backend, code)
	if err != nil {
		return err
	}
	s.Token = next.Token
	s.Accounts = next.Accounts
	if s.Account == "" {
		s.Account = next.Account
	}
	s.mu.Lock()
	s.access = ""
	s.mu.Unlock()
	return s.Save()
}

func (s *Session) Next(ctx context.Context) (mail.Wake, error) {
	for {
		if err := ctx.Err(); err != nil {
			return mail.Wake{}, err
		}
		wake, err := s.readOne(ctx)
		if err == nil {
			return wake, nil
		}
		timer := time.NewTimer(2 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			return mail.Wake{}, ctx.Err()
		case <-timer.C:
		}
	}
}

func (s *Session) readOne(ctx context.Context) (mail.Wake, error) {
	u, err := url.Parse(s.Backend)
	if err != nil {
		return mail.Wake{}, err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	default:
		u.Scheme = "ws"
	}
	u.Path = "/v1/ws"
	header := make(http.Header)
	if s.Token != "" {
		header.Set("Authorization", "Bearer "+s.Token)
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, _, err := dialer.DialContext(ctx, u.String(), header)
	if err != nil {
		return mail.Wake{}, err
	}
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(70 * time.Second))
	})
	var ev struct {
		Type      string `json:"type"`
		AccountID string `json:"account_id"`
		ThreadID  string `json:"thread_id"`
	}
	if err := conn.ReadJSON(&ev); err != nil {
		return mail.Wake{}, err
	}
	return mail.Wake{Type: ev.Type, Account: ev.AccountID, ThreadID: ev.ThreadID}, nil
}

func (s *Session) get(ctx context.Context, path string, dest any) error {
	return s.do(ctx, http.MethodGet, path, nil, dest)
}

func (s *Session) post(ctx context.Context, path string, body, dest any) error {
	return s.do(ctx, http.MethodPost, path, body, dest)
}

func (s *Session) do(ctx context.Context, method, path string, body, dest any) error {
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.Backend+path, rdr)
	if err != nil {
		return err
	}
	if s.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.Token)
	}
	if s.Account != "" && path != "/v1/auth/exchange" {
		req.Header.Set("X-Account-Id", s.Account)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := s.http
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return &mail.APIError{Op: path, Status: res.StatusCode}
	}
	if dest != nil && len(raw) > 0 {
		return json.Unmarshal(raw, dest)
	}
	return nil
}

var openBrowser = func(u string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u)
	case "linux":
		cmd = exec.Command("xdg-open", u)
	default:
		cmd = exec.Command("cmd", "/c", "start", u)
	}
	return cmd.Start()
}
