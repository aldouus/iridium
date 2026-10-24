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
	"time"
)

type gmailFakeItem struct {
	id, from, to, subject, snippet string
	unread, starred                bool
}

type gmailAPIFake struct {
	mu        sync.Mutex
	items     []gmailFakeItem
	listN     int
	getN      int
	batchN    int
	lastQ     string
	notFound  map[string]bool
	remain429 map[string]int
	fail500   map[string]bool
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

type batchReq struct {
	idx int
	id  string
}

func (f *gmailAPIFake) partStatus(id string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail500[id] {
		return http.StatusInternalServerError
	}
	if f.notFound[id] {
		return http.StatusNotFound
	}
	if f.remain429[id] > 0 {
		f.remain429[id]--
		return http.StatusTooManyRequests
	}
	return http.StatusOK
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
	var reqs []batchReq
	for i := 0; ; i++ {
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
		reqs = append(reqs, batchReq{idx: i, id: id})
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for i := len(reqs) - 1; i >= 0; i-- {
		rp := reqs[i]
		it, ok := f.find(rp.id)
		body, _ := json.Marshal(f.threadJSON(it))
		if !ok {
			body = []byte(`{}`)
		}
		status := f.partStatus(rp.id)
		h := make(textproto.MIMEHeader)
		h.Set("Content-Type", "application/http")
		h.Set("Content-ID", fmt.Sprintf("<response-%d>", rp.idx))
		part, err := mw.CreatePart(h)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(part, "HTTP/1.1 %d %s\r\nContent-Type: application/json\r\n\r\n%s", status, http.StatusText(status), body)
	}
	if err := mw.Close(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "multipart/mixed; boundary="+mw.Boundary())
	_, _ = w.Write(buf.Bytes())
}

func (f *gmailAPIFake) counts() (list, batch, get int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listN, f.batchN, f.getN
}

func (f *gmailAPIFake) resetCounts() {
	f.mu.Lock()
	f.listN, f.batchN, f.getN = 0, 0, 0
	f.mu.Unlock()
}

func TestGmailListPagesWithoutNPlusOne(t *testing.T) {
	fake := newGmailFake(55)
	fake.notFound = map[string]bool{"t1": true}
	fake.remain429 = map[string]int{"t3": 1}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	g := NewGmail("tok")
	g.HTTP = srv.Client()
	g.BaseURL = srv.URL
	g.Sleep = func(time.Duration) {}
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
	if page.Threads[0].ID != "t1" || page.Threads[0].Snippet == "" || page.Threads[0].Sender != "" {
		t.Fatalf("404 stub: %+v", page.Threads[0])
	}
	if page.Threads[1].Sender != "Sender 2" || page.Threads[1].Subject != "Subject 2" {
		t.Fatalf("reversed/response-id map: %+v", page.Threads[1])
	}
	if page.Threads[2].Sender != "Sender 3" {
		t.Fatalf("429 retry: %+v", page.Threads[2])
	}
	lists, batches, gets := fake.counts()
	if lists != 1 || batches < 2 || gets != 0 {
		t.Fatalf("calls list=%d batch=%d get=%d (want 1/>=2/0)", lists, batches, gets)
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
	if !strings.Contains(q, "zephyr") || !strings.Contains(q, "(") {
		t.Fatalf("q not grouped: %q", q)
	}

	fake.resetCounts()
	all, err := g.List(ctx, ListReq{Split: Important, MaxResults: 55})
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Threads) != 55 {
		t.Fatalf("all %d", len(all.Threads))
	}
	_, batches, gets = fake.counts()
	if batches != 2 || gets != 0 {
		t.Fatalf("chunked batch=%d get=%d (want 2/0)", batches, gets)
	}

	fake.fail500 = map[string]bool{"t2": true}
	if _, err := g.List(ctx, ListReq{Split: Important, MaxResults: 2}); err == nil {
		t.Fatal("expected 5xx from List")
	}
}
