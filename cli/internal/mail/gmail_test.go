package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestGmailGetEscapesAndAttachmentFetch(t *testing.T) {
	escPlain := base64.URLEncoding.EncodeToString([]byte("hello\x1b]0;pwned\x07\x1b]52;c;eA==\x07\x1b[2Jworld"))
	escHTML := base64.URLEncoding.EncodeToString([]byte("hi&#27;]0;entpwn&#7;yy"))
	escName := "esc\x1b]0;x\x07.txt"
	stdRaw := []byte{0xfb, 0xef, 0xbe}
	stdB64 := base64.StdEncoding.EncodeToString(stdRaw)
	hide := base64.URLEncoding.EncodeToString([]byte("Use the operator:\n\n> go test ./...\n\nThen ship it."))
	fetches := 0
	payload := `{
	  "id": "t-esc",
	  "messages": [{
	    "id": "m-esc",
	    "snippet": "hello",
	    "payload": {
	      "mimeType": "multipart/mixed",
	      "headers": [
	        {"name":"From","value":"Ada\u001b]0;x\u0007"},
	        {"name":"Subject","value":"Hi\u001b[2J"},
	        {"name":"Date","value":"Tue"}
	      ],
	      "parts": [
	        {"mimeType":"text/plain","body":{"data":"` + escPlain + `"}},
	        {"filename":` + jsonFilename(escName) + `,"mimeType":"application/pdf","body":{"attachmentId":"AN1d","size":99}}
	      ]
	    }
	  },{
	    "id": "m-html-esc",
	    "payload": {
	      "mimeType": "text/html",
	      "headers": [{"name":"From","value":"Ada"}],
	      "body": {"data":"` + escHTML + `"}
	    }
	  },{
	    "id": "m-quote",
	    "payload": {
	      "mimeType": "text/plain",
	      "headers": [{"name":"From","value":"You"}],
	      "body": {"data":"` + hide + `"}
	    }
	  }]
	}`
	g := NewGmail("tok")
	g.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "/attachments/") {
			fetches++
			switch {
			case strings.Contains(req.URL.Path, "AN1d"):
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header)}, nil
			case strings.Contains(req.URL.Path, "HUGE"):
				encN := (4 << 20) + 128
				body := io.MultiReader(
					strings.NewReader(`{"data":"`),
					&repeatByte{b: 'A', n: encN},
					strings.NewReader(`"}`),
				)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(body), Header: make(http.Header)}, nil
			case strings.Contains(req.URL.Path, "STDB64"):
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":"` + stdB64 + `"}`)), Header: make(http.Header)}, nil
			case strings.Contains(req.URL.Path, "BADB64"):
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":"!!!!"}`)), Header: make(http.Header)}, nil
			default:
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header)}, nil
			}
		}
		if !strings.Contains(req.URL.Path, "/threads/t-esc") {
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header)}, nil
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(payload)),
		}, nil
	})}
	th, err := g.Get(context.Background(), "t-esc")
	if err != nil {
		t.Fatal(err)
	}
	if fetches != 0 {
		t.Fatalf("Get fetched attachments %d times", fetches)
	}
	if strings.Contains(th.Subject, "\x1b") || strings.Contains(th.Sender, "\x1b") {
		t.Fatalf("header escape %q %q", th.Subject, th.Sender)
	}
	if strings.Contains(th.Messages[0].Body, "\x1b") || strings.Contains(th.Messages[0].Body, "\x07") {
		t.Fatalf("body escape %q", th.Messages[0].Body)
	}
	if strings.Contains(th.Messages[1].Body, "\x1b") || strings.Contains(th.Messages[1].Body, "\x07") {
		t.Fatalf("html escape %q", th.Messages[1].Body)
	}
	if strings.Contains(th.Messages[0].Attachments[0].Filename, "\x1b") {
		t.Fatalf("filename escape %q", th.Messages[0].Attachments[0].Filename)
	}
	if th.Messages[0].Attachments[0].AttachmentID != "AN1d" || len(th.Messages[0].Attachments[0].Data) != 0 {
		t.Fatalf("id-only %+v", th.Messages[0].Attachments[0])
	}
	if !strings.Contains(th.Messages[2].Body, "Then ship it") || th.Messages[2].Quote != "" {
		t.Fatalf("quote hid text %q / %q", th.Messages[2].Body, th.Messages[2].Quote)
	}
	if err := g.WriteAttachment(context.Background(), "m-esc", "AN1d", io.Discard); err == nil {
		t.Fatal("expected 404")
	}
	var huge bytes.Buffer
	if err := g.WriteAttachment(context.Background(), "m-esc", "HUGE", &huge); err != nil {
		t.Fatalf("huge: %v", err)
	}
	if huge.Len() != ((4<<20)+128)/4*3 {
		t.Fatalf("huge len %d", huge.Len())
	}
	var stdBuf bytes.Buffer
	if err := g.WriteAttachment(context.Background(), "m-esc", "STDB64", &stdBuf); err != nil {
		t.Fatalf("std b64: %v", err)
	}
	if !bytes.Equal(stdBuf.Bytes(), stdRaw) {
		t.Fatalf("std b64 %q", stdBuf.Bytes())
	}
	if err := g.WriteAttachment(context.Background(), "m-esc", "BADB64", io.Discard); err == nil {
		t.Fatal("expected decode error")
	}
}

func jsonFilename(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

type repeatByte struct {
	b byte
	n int
}

func (r *repeatByte) Read(p []byte) (int, error) {
	if r.n <= 0 {
		return 0, io.EOF
	}
	k := len(p)
	if k > r.n {
		k = r.n
	}
	for i := 0; i < k; i++ {
		p[i] = r.b
	}
	r.n -= k
	return k, nil
}
