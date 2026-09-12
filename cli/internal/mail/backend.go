package mail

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
	"time"

	"iridium/internal/config"
)

type Session struct {
	Token   string `json:"token"`
	Account string `json:"account,omitempty"`
}

type Backend struct {
	Base    string
	Token   string
	Account string
	HTTP    *http.Client
}

var openURL = openBrowser

func NewBackend(base, token, account string) *Backend {
	return &Backend{
		Base:    strings.TrimRight(base, "/"),
		Token:   token,
		Account: account,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

func LoadSession() (Session, bool) {
	raw, err := os.ReadFile(config.SessionPath())
	if err != nil {
		return Session{}, false
	}
	var s Session
	if json.Unmarshal(raw, &s) != nil || s.Token == "" {
		return Session{}, false
	}
	return s, true
}

func SaveSession(s Session) error {
	if err := config.EnsureDir(); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(config.SessionPath(), raw, 0o600)
}

func Restore(base string) (*Backend, error) {
	sess, ok := LoadSession()
	if !ok {
		return nil, fmt.Errorf("not signed in")
	}
	b := NewBackend(base, sess.Token, sess.Account)
	if err := b.Ping(context.Background()); err != nil {
		return nil, err
	}
	return b, nil
}

func Login(ctx context.Context, backendURL string) (*Backend, error) {
	backendURL = strings.TrimRight(backendURL, "/")
	if err := pingHealth(ctx, backendURL); err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	next := fmt.Sprintf("http://127.0.0.1:%d/callback", port)
	start := backendURL + "/v1/auth/google?next=" + url.QueryEscape(next)

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		if e := r.URL.Query().Get("error"); e != "" {
			errCh <- fmt.Errorf("%s", e)
			fmt.Fprint(w, "auth failed")
			return
		}
		code := r.URL.Query().Get("code")
		if code == "" {
			http.Error(w, "code", http.StatusBadRequest)
			return
		}
		codeCh <- code
		fmt.Fprint(w, "signed in — return to iridium")
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Shutdown(context.Background())

	if err := openURL(start); err != nil {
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

	b := NewBackend(backendURL, "", "")
	token, err := b.exchange(ctx, code)
	if err != nil {
		return nil, err
	}
	b.Token = token
	account, err := b.me(ctx)
	if err != nil {
		return nil, err
	}
	b.Account = account
	if err := SaveSession(Session{Token: token, Account: account}); err != nil {
		return nil, err
	}
	return b, nil
}

func pingHealth(ctx context.Context, base string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/healthz", nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("backend unreachable: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("backend unreachable: %s", res.Status)
	}
	return nil
}

func (b *Backend) Ping(ctx context.Context) error {
	_, err := b.me(ctx)
	return err
}

func (b *Backend) exchange(ctx context.Context, code string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	if err := b.post(ctx, "/v1/auth/exchange", map[string]string{"code": code}, &out); err != nil {
		return "", err
	}
	if out.Token == "" {
		return "", fmt.Errorf("empty session")
	}
	return out.Token, nil
}

func (b *Backend) me(ctx context.Context) (string, error) {
	var out struct {
		Account string `json:"account"`
	}
	if err := b.get(ctx, "/v1/me", &out); err != nil {
		return "", err
	}
	return out.Account, nil
}

func (b *Backend) List(ctx context.Context, split Split) ([]Thread, error) {
	var out struct {
		Threads []Thread `json:"threads"`
	}
	if err := b.get(ctx, "/v1/mail/threads?split="+url.QueryEscape(string(split)), &out); err != nil {
		return nil, err
	}
	return out.Threads, nil
}

func (b *Backend) Get(ctx context.Context, id string) (Thread, error) {
	var th Thread
	if err := b.get(ctx, "/v1/mail/threads/"+url.PathEscape(id), &th); err != nil {
		return Thread{}, err
	}
	return th, nil
}

func (b *Backend) Modify(ctx context.Context, id string, act Action) error {
	return b.send(ctx, http.MethodPost, "/v1/mail/threads/"+url.PathEscape(id)+"/modify", map[string]string{"action": string(act)}, nil)
}

func (b *Backend) Send(ctx context.Context, req SendReq) error {
	return b.post(ctx, "/v1/mail/send", req, nil)
}

func (b *Backend) Undo(_ context.Context) error {
	return fmt.Errorf("nothing to undo")
}

func (b *Backend) get(ctx context.Context, path string, out any) error {
	return b.send(ctx, http.MethodGet, path, nil, out)
}

func (b *Backend) post(ctx context.Context, path string, in, out any) error {
	return b.send(ctx, http.MethodPost, path, in, out)
}

func (b *Backend) send(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.Base+path, body)
	if err != nil {
		return err
	}
	if b.Token != "" {
		req.Header.Set("Authorization", "Bearer "+b.Token)
	}
	if b.Account != "" {
		req.Header.Set("X-Account-Id", b.Account)
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	httpClient := b.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("backend %s: %s", res.Status, strings.TrimSpace(string(raw)))
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func openBrowser(u string) error {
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
