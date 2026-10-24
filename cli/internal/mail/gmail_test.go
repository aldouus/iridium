package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

type gmailFakeItem struct {
	id, from, to, subject, snippet string
	unread, starred                bool
}

type gmailAPIFake struct {
	mu     sync.Mutex
	items  []gmailFakeItem
	listN  int
	getN   int
	batchN int
	lastQ  string
}

func newGmailFake(n int) *gmailAPIFake {
	f := &gmailAPIFake{}
	for i := 0; i < n; i++ {
		it := gmailFakeItem{
			id:      fmt.Sprintf("t%d", i+1),
			from:    fmt.Sprintf("Sender %d", i+1),
			to:      "you@local",
			subject: fmt.Sprintf("Subject %d", i+1),
			snippet: fmt.Sprintf("Snippet %d", i+1),
			unread:  i%3 == 0,
		}
		if i == 53 {
			it.from = "Hidden Zephyr"
			it.subject = "Needle zephyr hidden"
			it.snippet = "only on page two"
		}
		f.items = append(f.items, it)
	}
	return f
}

func (f *gmailAPIFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/batch/gmail/v1"):
		f.serveBatch(w, r)
	case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/threads/"):
		f.serveGet(w, r)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/threads"):
		f.serveList(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *gmailAPIFake) filtered(q string) []gmailFakeItem {
	terms := searchTerms(q)
	if len(terms) == 0 {
		return f.items
	}
	var out []gmailFakeItem
	for _, it := range f.items {
		blob := strings.ToLower(it.from + " " + it.subject + " " + it.snippet)
		ok := true
		for _, term := range terms {
			if !strings.Contains(blob, term) {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, it)
		}
	}
	return out
}

func searchTerms(q string) []string {
	var terms []string
	for _, f := range strings.Fields(q) {
		if strings.Contains(f, ":") || strings.HasPrefix(f, "-") || f == "OR" {
			continue
		}
		f = strings.Trim(f, "()")
		if f != "" {
			terms = append(terms, strings.ToLower(f))
		}
	}
	return terms
}

func (f *gmailAPIFake) find(id string) (gmailFakeItem, bool) {
	for _, it := range f.items {
		if it.id == id {
			return it, true
		}
	}
	return gmailFakeItem{}, false
}

func (f *gmailAPIFake) threadJSON(it gmailFakeItem) map[string]any {
	labels := []string{"INBOX"}
	if it.unread {
		labels = append(labels, "UNREAD")
	}
	if it.starred {
		labels = append(labels, "STARRED")
	}
	return map[string]any{
		"id": it.id,
		"messages": []map[string]any{{
			"snippet":  it.snippet,
			"labelIds": labels,
			"payload": map[string]any{
				"headers": []map[string]string{
					{"name": "From", "value": it.from},
					{"name": "To", "value": it.to},
					{"name": "Subject", "value": it.subject},
				},
			},
		}},
	}
}

func (f *gmailAPIFake) serveList(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.listN++
	f.lastQ = r.URL.Query().Get("q")
	items := f.filtered(f.lastQ)
	f.mu.Unlock()

	max, _ := strconv.Atoi(r.URL.Query().Get("maxResults"))
	if max <= 0 {
		max = 50
	}
	off := 0
	if tok := r.URL.Query().Get("pageToken"); tok != "" {
		off, _ = strconv.Atoi(tok)
	}
	if off < 0 {
		off = 0
	}
	if off > len(items) {
		off = len(items)
	}
	end := off + max
	if end > len(items) {
		end = len(items)
	}
	var out struct {
		Threads []struct {
			ID, Snippet string
		} `json:"threads"`
		NextPageToken string `json:"nextPageToken,omitempty"`
	}
	for _, it := range items[off:end] {
		out.Threads = append(out.Threads, struct{ ID, Snippet string }{it.id, it.snippet})
	}
	if end < len(items) {
		out.NextPageToken = strconv.Itoa(end)
	}
	_ = json.NewEncoder(w).Encode(out)
}

func (f *gmailAPIFake) serveGet(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.getN++
	id := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	it, ok := f.find(id)
	f.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	_ = json.NewEncoder(w).Encode(f.threadJSON(it))
}

func (f *gmailAPIFake) serveBatch(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.batchN++
	f.mu.Unlock()
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		raw, _ := io.ReadAll(p)
		line := strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0])
		path := strings.TrimPrefix(line, "GET ")
		path = strings.Fields(path)[0]
		u, err := url.Parse(path)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		id := u.Path[strings.LastIndex(u.Path, "/")+1:]
		it, ok := f.find(id)
		body, _ := json.Marshal(f.threadJSON(it))
		if !ok {
			body = []byte(`{}`)
		}
		h := make(textproto.MIMEHeader)
		h.Set("Content-Type", "application/http")
		h.Set("Content-ID", p.Header.Get("Content-ID"))
		part, err := mw.CreatePart(h)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(part, "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n\r\n%s", body)
	}
	if err := mw.Close(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "multipart/mixed; boundary="+mw.Boundary())
	_, _ = w.Write(buf.Bytes())
}

func TestGmailListPagesWithoutNPlusOne(t *testing.T) {
	fake := newGmailFake(55)
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	g := NewGmail("tok")
	g.HTTP = srv.Client()
	g.BaseURL = srv.URL
	ctx := context.Background()

	page, err := g.List(ctx, ListReq{Split: Important})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Threads) != 50 {
		t.Fatalf("got %d", len(page.Threads))
	}
	if page.NextPageToken == "" {
		t.Fatal("expected next page")
	}
	if page.Threads[0].Sender == "" || page.Threads[0].Subject == "" {
		t.Fatalf("metadata missing: %+v", page.Threads[0])
	}
	fake.mu.Lock()
	lists, gets, batches := fake.listN, fake.getN, fake.batchN
	fake.mu.Unlock()
	if lists != 1 || batches != 1 || gets != 0 {
		t.Fatalf("calls list=%d batch=%d get=%d (want 1/1/0)", lists, gets, batches)
	}

	page2, err := g.List(ctx, ListReq{Split: Important, PageToken: page.NextPageToken})
	if err != nil {
		t.Fatal(err)
	}
	if len(page2.Threads) != 5 {
		t.Fatalf("page2 %d", len(page2.Threads))
	}
	found := false
	for _, th := range page2.Threads {
		if strings.Contains(strings.ToLower(th.Sender+" "+th.Subject), "zephyr") {
			found = true
		}
	}
	if !found {
		t.Fatal("page2 missing zephyr")
	}

	hit, err := g.List(ctx, ListReq{Split: Important, Query: "zephyr"})
	if err != nil {
		t.Fatal(err)
	}
	if len(hit.Threads) != 1 {
		t.Fatalf("search %d", len(hit.Threads))
	}
	if !strings.Contains(strings.ToLower(hit.Threads[0].Sender+" "+hit.Threads[0].Subject), "zephyr") {
		t.Fatalf("%+v", hit.Threads[0])
	}
	fake.mu.Lock()
	q := fake.lastQ
	fake.mu.Unlock()
	if !strings.Contains(q, "zephyr") {
		t.Fatalf("q not sent: %q", q)
	}
}
