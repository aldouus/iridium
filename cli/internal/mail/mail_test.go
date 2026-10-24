package mail

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDemoSplitsAndDone(t *testing.T) {
	m := Demo()
	ctx := context.Background()
	imp, err := m.List(ctx, Important)
	if err != nil || len(imp) != 4 {
		t.Fatalf("important %d %v", len(imp), err)
	}
	oth, err := m.List(ctx, Other)
	if err != nil || len(oth) != 3 {
		t.Fatalf("other %d %v", len(oth), err)
	}
	if err := m.Modify(ctx, "1", ActDone); err != nil {
		t.Fatal(err)
	}
	imp, _ = m.List(ctx, Important)
	if len(imp) != 3 {
		t.Fatalf("after done %d", len(imp))
	}
	if err := m.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	imp, _ = m.List(ctx, Important)
	if len(imp) != 4 {
		t.Fatalf("after undo %d", len(imp))
	}
}

func TestSendReplyAll(t *testing.T) {
	m := Demo()
	th, _ := m.Get(context.Background(), "1")
	rec := th.ReplyTo(m.Owner(), true)
	to := rec.To
	if to == "" {
		t.Fatal("empty recipients")
	}
	if strings.Contains(strings.ToLower(to), "you@local") {
		t.Fatalf("owner still in to: %q", to)
	}
	if err := m.Send(context.Background(), SendReq{ThreadID: "1", To: to, Subject: "Re: Notes", Body: "ok", ReplyAll: true}); err != nil {
		t.Fatal(err)
	}
	if m.Last.Body != "ok" {
		t.Fatalf("%+v", m.Last)
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := Truncate("one two three four", 8); got != "one two…" {
		t.Fatalf("%q", got)
	}
}

func TestGmailModifyActions(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	fake := &gmailFake{labels: []map[string]string{
		{"id": "INBOX", "name": "INBOX"},
		{"id": "Label_1", "name": "work"},
		{"id": "Label_snooze", "name": "snoozed"},
	}}
	api := httptest.NewServer(fake)
	t.Cleanup(api.Close)
	unsubSrv := httptest.NewTLSServer(fake)
	t.Cleanup(unsubSrv.Close)
	fake.unsubURL = "https://example.com/unsub"
	unsubLookup = func(_ context.Context, host string) ([]net.IP, error) {
		if host == "example.com" {
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		}
		return nil, fmt.Errorf("no such host")
	}
	unsubDial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", unsubSrv.Listener.Addr().String())
	}
	unsubTLS = &tls.Config{InsecureSkipVerify: true}
	t.Cleanup(func() { unsubLookup, unsubDial, unsubTLS = nil, nil, nil })
	g := NewGmail("tok")
	g.HTTP = &http.Client{Transport: gmailRewrite{base: http.DefaultTransport, host: api.URL}}
	g.snooze = NewSnoozeFile(t.TempDir())
	g.me = NewProfile(t.TempDir())
	ctx := context.Background()

	if err := g.Modify(ctx, "tid", ActLabel.WithArg("work")); err != nil {
		t.Fatal(err)
	}
	if err := g.Modify(ctx, "tid", ActMove.WithArg("work")); err != nil {
		t.Fatal(err)
	}
	if err := g.Modify(ctx, "tid", ActRemoveLabel); err != nil {
		t.Fatal(err)
	}
	if err := g.Modify(ctx, "tid", ActUnsub); err != nil {
		t.Fatal(err)
	}
	if len(fake.unsub) != 1 || fake.unsub[0].Method != http.MethodPost || fake.unsub[0].Body != "List-Unsubscribe=One-Click" {
		t.Fatalf("unsub %+v", fake.unsub)
	}
	if fake.unsubGET {
		t.Fatal("unsubscribe used GET")
	}
	fake.unsubURL = "https://127.0.0.1/unsub"
	if err := g.Modify(ctx, "tid", ActUnsub); err == nil {
		t.Fatal("loopback unsubscribe should fail")
	}
	fake.unsubURL = "https://example.com/bounce"
	if err := g.Modify(ctx, "tid", ActUnsub); err == nil {
		t.Fatal("redirect should fail")
	}
	when := time.Date(2026, 10, 25, 9, 0, 0, 0, time.UTC)
	if err := g.Modify(ctx, "tid", ActRemind.WithArg(when.Format(time.RFC3339))); err != nil {
		t.Fatal(err)
	}
	if fake.created != "" {
		t.Fatalf("minted extra label %q", fake.created)
	}
	modifies := fake.modifies()
	if !hasModify(modifies, []string{"Label_1"}, nil) {
		t.Fatalf("label: %+v", modifies)
	}
	if !hasModify(modifies, []string{"Label_1"}, []string{"INBOX"}) {
		t.Fatalf("move: %+v", modifies)
	}
	if !hasModify(modifies, nil, []string{"Label_1"}) {
		t.Fatalf("remove: %+v", modifies)
	}
	if !hasModify(modifies, nil, []string{"INBOX", "UNREAD"}) {
		t.Fatalf("unsub archive: %+v", modifies)
	}
	if !hasModify(modifies, []string{"Label_snooze"}, []string{"INBOX"}) {
		t.Fatalf("remind: %+v", modifies)
	}
}

func TestSafePOSTHosts(t *testing.T) {
	ctx := context.Background()
	lookup := func(_ context.Context, host string) ([]net.IP, error) {
		switch strings.ToLower(strings.TrimRight(host, ".")) {
		case "127.0.0.1.nip.io":
			return []net.IP{net.ParseIP("127.0.0.1")}, nil
		case "mixed.example":
			return []net.IP{net.ParseIP("93.184.216.34"), net.ParseIP("127.0.0.1")}, nil
		case "example.com":
			return []net.IP{net.ParseIP("93.184.216.34")}, nil
		default:
			return nil, fmt.Errorf("no such host")
		}
	}
	for _, tc := range []struct {
		host string
		ok   bool
	}{
		{"LOCALHOST", false},
		{"LocalHost", false},
		{"localhost.", false},
		{"ip6-localhost", false},
		{"127.0.0.1.nip.io", false},
		{"[64:ff9b::7f00:1]", false},
		{"[64:ff9b:1::7f00:1]", false},
		{"[2002:7f00:1::]", false},
		{"0.0.0.1", false},
		{"[fec0::1]", false},
		{"100.64.0.1", false},
		{"mixed.example", false},
		{"example.com", true},
	} {
		d := &unsubDialer{lookup: lookup}
		u := Unsub{HTTP: "https://" + tc.host + "/leave", Post: "List-Unsubscribe=One-Click"}
		err := d.vet(ctx, u)
		if tc.ok {
			if err != nil {
				t.Fatalf("%s: %v", tc.host, err)
			}
			t.Logf("ALLOWED %s", tc.host)
			continue
		}
		if err == nil {
			t.Fatalf("%s: allowed", tc.host)
		}
		t.Logf("DENIED  %s (%v)", tc.host, err)
	}
}

func TestUnsubPOSTProxy(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("ALL_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "")
	fake := &gmailFake{}
	srv := httptest.NewTLSServer(fake)
	t.Cleanup(srv.Close)
	unsubLookup = func(_ context.Context, host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	}
	unsubDial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
	}
	unsubTLS = &tls.Config{InsecureSkipVerify: true}
	t.Cleanup(func() { unsubLookup, unsubDial, unsubTLS = nil, nil, nil })
	u := Unsub{HTTP: "https://example.com/unsub", Post: "List-Unsubscribe=One-Click"}
	if err := u.POST(context.Background()); err != nil {
		t.Fatalf("proxy env blocked post: %v", err)
	}
	if len(fake.unsub) != 1 || fake.unsub[0].Method != http.MethodPost {
		t.Fatalf("unsub %+v", fake.unsub)
	}
	t.Log("ALLOWED example.com with HTTP(S)_PROXY set")
}

func TestGmailStateRace(t *testing.T) {
	t.Setenv("IRIDIUM_CONFIG_DIR", t.TempDir())
	fake := &gmailFake{labels: []map[string]string{
		{"id": "INBOX", "name": "INBOX"},
		{"id": "Label_1", "name": "work"},
	}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	g := NewGmail("tok")
	g.HTTP = &http.Client{Transport: gmailRewrite{base: http.DefaultTransport, host: srv.URL}}
	g.snooze = NewSnoozeFile(t.TempDir())
	g.me = NewProfile(t.TempDir())
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = g.Get(ctx, "tid")
			_ = g.Owner()
			_ = g.ensureProfile(ctx)
			_ = g.userLabelNames(ctx, []string{"Label_1"})
		}()
	}
	wg.Wait()
}

type unsubCall struct {
	Method string
	Host   string
	Body   string
}

type gmailFake struct {
	mu       sync.Mutex
	labels   []map[string]string
	unsubURL string
	unsub    []unsubCall
	unsubGET bool
	created  string
	reqs     []string
}

func (f *gmailFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, r.Method+" "+r.URL.Path+" "+string(body))
	switch {
	case r.URL.Path == "/unsub" || r.URL.Path == "/bounce":
		if r.Method == http.MethodGet {
			f.unsubGET = true
		}
		f.unsub = append(f.unsub, unsubCall{Method: r.Method, Host: r.Host, Body: string(body)})
		if r.URL.Path == "/bounce" {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	case r.URL.Path == "/gmail/v1/users/me/labels" && r.Method == http.MethodGet:
		raw, _ := json.Marshal(map[string]any{"labels": f.labels})
		_, _ = w.Write(raw)
	case r.URL.Path == "/gmail/v1/users/me/labels" && r.Method == http.MethodPost:
		var in struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(body, &in)
		f.created = in.Name
		id := "Label_2"
		f.labels = append(f.labels, map[string]string{"id": id, "name": in.Name})
		raw, _ := json.Marshal(map[string]string{"id": id, "name": in.Name})
		_, _ = w.Write(raw)
	case strings.HasSuffix(r.URL.Path, "/modify"):
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	case r.URL.Path == "/gmail/v1/users/me/profile":
		_, _ = w.Write([]byte(`{"emailAddress":"me@example.com"}`))
	case strings.Contains(r.URL.Path, "/threads/"):
		raw, _ := json.Marshal(map[string]any{
			"id": "tid",
			"messages": []map[string]any{{
				"labelIds": []string{"INBOX", "UNREAD", "Label_1"},
				"payload": map[string]any{
					"headers": []map[string]string{
						{"name": "From", "value": "News <news@lists.example.com>"},
						{"name": "To", "value": "me@example.com"},
						{"name": "Message-ID", "value": "<m1@lists.example.com>"},
						{"name": "List-Unsubscribe", "value": "<" + f.unsubURL + ">"},
						{"name": "List-Unsubscribe-Post", "value": "List-Unsubscribe=One-Click"},
					},
				},
			}},
		})
		_, _ = w.Write(raw)
	default:
		http.NotFound(w, r)
	}
}

func (f *gmailFake) modifies() []map[string][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []map[string][]string
	for _, req := range f.reqs {
		if !strings.Contains(req, "/modify") {
			continue
		}
		_, payload, _ := strings.Cut(req, "/modify ")
		var parsed struct {
			Add    []string `json:"addLabelIds"`
			Remove []string `json:"removeLabelIds"`
		}
		if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
			continue
		}
		out = append(out, map[string][]string{"add": parsed.Add, "remove": parsed.Remove})
	}
	return out
}

func hasModify(got []map[string][]string, add, remove []string) bool {
	for _, m := range got {
		if sameIDs(m["add"], add) && sameIDs(m["remove"], remove) {
			return true
		}
	}
	return false
}

func sameIDs(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[string]int{}
	for _, x := range a {
		seen[x]++
	}
	for _, x := range b {
		seen[x]--
		if seen[x] < 0 {
			return false
		}
	}
	return true
}

type gmailRewrite struct {
	base http.RoundTripper
	host string
}

func (r gmailRewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != "gmail.googleapis.com" && req.URL.Host != "example.com" {
		return r.base.RoundTrip(req)
	}
	clone := req.Clone(req.Context())
	u, err := url.Parse(r.host)
	if err != nil {
		return nil, err
	}
	clone.URL.Scheme = u.Scheme
	clone.URL.Host = u.Host
	clone.Host = u.Host
	return r.base.RoundTrip(clone)
}
