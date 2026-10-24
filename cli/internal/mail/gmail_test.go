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

func TestGmailGetHTMLAndAttachment(t *testing.T) {
	plain := base64.URLEncoding.EncodeToString([]byte("Can you look at the attached draft?"))
	quote := base64.URLEncoding.EncodeToString([]byte("Looks good.\n\nOn Tuesday, Ada wrote:\n> earlier note"))
	htmlBody := base64.URLEncoding.EncodeToString([]byte("<p>Updated draft is the <b>noon</b> version.</p>"))
	att := base64.URLEncoding.EncodeToString([]byte("Iridium draft v2\n"))
	threadJSON := `{
	  "id": "t1",
	  "messages": [
	    {
	      "id": "m1",
	      "snippet": "attached draft",
	      "payload": {
	        "mimeType": "multipart/mixed",
	        "headers": [
	          {"name":"From","value":"Ada Lovelace"},
	          {"name":"To","value":"you@local"},
	          {"name":"Subject","value":"Notes from Tuesday"},
	          {"name":"Date","value":"Tue 10:04"}
	        ],
	        "parts": [
	          {"mimeType":"text/plain","body":{"data":"` + plain + `"}},
	          {"filename":"draft.txt","mimeType":"text/plain","body":{"data":"` + att + `","size":16}}
	        ]
	      }
	    },
	    {
	      "id": "m2",
	      "snippet": "Looks good",
	      "payload": {
	        "mimeType": "text/plain",
	        "headers": [
	          {"name":"From","value":"You"},
	          {"name":"Date","value":"Tue 10:18"}
	        ],
	        "body": {"data":"` + quote + `"}
	      }
	    },
	    {
	      "id": "m3",
	      "snippet": "HTML only",
	      "payload": {
	        "mimeType": "text/html",
	        "headers": [
	          {"name":"From","value":"Ada Lovelace"},
	          {"name":"Date","value":"Tue 11:02"}
	        ],
	        "body": {"data":"` + htmlBody + `"}
	      }
	    }
	  ]
	}`
	g := NewGmail("tok")
	g.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "Bearer tok" {
			t.Fatalf("auth %s", req.Header.Get("Authorization"))
		}
		if !strings.Contains(req.URL.Path, "/threads/t1") {
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header)}, nil
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(threadJSON)),
		}, nil
	})}
	th, err := g.Get(context.Background(), "t1")
	if err != nil {
		t.Fatal(err)
	}
	if th.Subject != "Notes from Tuesday" || len(th.Messages) != 3 {
		t.Fatalf("%s msgs=%d", th.Subject, len(th.Messages))
	}
	if th.Messages[0].Body != "Can you look at the attached draft?" {
		t.Fatalf("plain %q", th.Messages[0].Body)
	}
	if len(th.Messages[0].Attachments) != 1 || th.Messages[0].Attachments[0].Filename != "draft.txt" {
		t.Fatalf("atts %+v", th.Messages[0].Attachments)
	}
	if string(th.Messages[0].Attachments[0].Data) != "Iridium draft v2\n" {
		t.Fatalf("att data %q", th.Messages[0].Attachments[0].Data)
	}
	if th.Messages[1].Quote == "" || !strings.Contains(th.Messages[1].Quote, "earlier note") {
		t.Fatalf("quote %q / %q", th.Messages[1].Body, th.Messages[1].Quote)
	}
	if strings.Contains(th.Messages[2].Body, "<") || !strings.Contains(th.Messages[2].Body, "noon version") {
		t.Fatalf("html %q", th.Messages[2].Body)
	}

	escPlain := base64.URLEncoding.EncodeToString([]byte("hello\x1b]0;pwned\x07\x1b]52;c;eA==\x07\x1b[2Jworld"))
	escHTML := base64.URLEncoding.EncodeToString([]byte("hi&#27;]0;entpwn&#7;yy"))
	escName := "esc\x1b]0;x\x07.txt"
	stdRaw := []byte{0xfb, 0xef, 0xbe}
	stdB64 := base64.StdEncoding.EncodeToString(stdRaw)
	fetches := 0
	escJSON := `{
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
	        {"filename":` + jsonFilename(escName) + `,"mimeType":"application/pdf","body":{"attachmentId":"AN1d","size":99}},
	        {"filename":"empty.bin","mimeType":"application/octet-stream","body":{"size":0}},
	        {"filename":"notes.pdf","mimeType":"application/pdf","body":{"attachmentId":"AN2d","size":3}}
	      ]
	    }
	  },{
	    "id": "m-html-esc",
	    "payload": {
	      "mimeType": "text/html",
	      "headers": [{"name":"From","value":"Ada"}],
	      "body": {"data":"` + escHTML + `"}
	    }
	  }]
	}`
	g2 := NewGmail("tok")
	g2.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if strings.Contains(req.URL.Path, "/attachments/") {
			fetches++
			if strings.Contains(req.URL.Path, "AN1d") {
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header)}, nil
			}
			if strings.Contains(req.URL.Path, "HUGE") {
				encN := (4 << 20) + 128
				body := io.MultiReader(
					strings.NewReader(`{"size":`),
					strings.NewReader("1"),
					strings.NewReader(`,"data":"`),
					&repeatByte{b: 'A', n: encN},
					strings.NewReader(`"}`),
				)
				return &http.Response{StatusCode: 200, Body: io.NopCloser(body), Header: make(http.Header)}, nil
			}
			if strings.Contains(req.URL.Path, "STDB64") {
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(`{"size":3,"data":"` + stdB64 + `"}`)),
					Header:     make(http.Header),
				}, nil
			}
			if strings.Contains(req.URL.Path, "BADB64") {
				return &http.Response{
					StatusCode: 200,
					Body:       io.NopCloser(strings.NewReader(`{"size":4,"data":"!!!!"}`)),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header)}, nil
		}
		if !strings.Contains(req.URL.Path, "/threads/t-esc") {
			return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("no")), Header: make(http.Header)}, nil
		}
		return &http.Response{
			StatusCode: 200,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader(escJSON)),
		}, nil
	})}
	th2, err := g2.Get(context.Background(), "t-esc")
	if err != nil {
		t.Fatal(err)
	}
	if fetches != 0 {
		t.Fatalf("Get fetched attachments %d times", fetches)
	}
	if strings.Contains(th2.Subject, "\x1b") || strings.Contains(th2.Sender, "\x1b") {
		t.Fatalf("header escape %q %q", th2.Subject, th2.Sender)
	}
	if strings.Contains(th2.Messages[0].Body, "\x1b") || strings.Contains(th2.Messages[0].Body, "\x07") {
		t.Fatalf("body escape %q", th2.Messages[0].Body)
	}
	if !strings.Contains(th2.Messages[0].Body, "hello") || !strings.Contains(th2.Messages[0].Body, "world") {
		t.Fatalf("stripped too much %q", th2.Messages[0].Body)
	}
	if strings.Contains(th2.Messages[1].Body, "\x1b") || strings.Contains(th2.Messages[1].Body, "\x07") {
		t.Fatalf("html escape %q", th2.Messages[1].Body)
	}
	if th2.Messages[0].Attachments[0].Filename != "escx.txt" && th2.Messages[0].Attachments[0].Filename != "esc.txt" {
		if strings.Contains(th2.Messages[0].Attachments[0].Filename, "\x1b") {
			t.Fatalf("filename escape %q", th2.Messages[0].Attachments[0].Filename)
		}
	}
	if th2.Messages[0].Attachments[0].AttachmentID != "AN1d" || len(th2.Messages[0].Attachments[0].Data) != 0 {
		t.Fatalf("id-only %+v", th2.Messages[0].Attachments[0])
	}
	var buf strings.Builder
	if err := g2.WriteAttachment(context.Background(), "m-esc", "AN1d", &buf); err == nil {
		t.Fatal("expected 404 download error")
	}
	if fetches == 0 {
		t.Fatal("WriteAttachment did not fetch")
	}
	var huge bytes.Buffer
	if err := g2.WriteAttachment(context.Background(), "m-esc", "HUGE", &huge); err != nil {
		t.Fatalf("huge: %v", err)
	}
	wantHuge := ((4 << 20) + 128) / 4 * 3
	if huge.Len() != wantHuge {
		t.Fatalf("huge len %d want %d", huge.Len(), wantHuge)
	}
	var stdBuf bytes.Buffer
	if err := g2.WriteAttachment(context.Background(), "m-esc", "STDB64", &stdBuf); err != nil {
		t.Fatalf("std b64: %v", err)
	}
	if !bytes.Equal(stdBuf.Bytes(), stdRaw) {
		t.Fatalf("std b64 %q", stdBuf.Bytes())
	}
	if err := g2.WriteAttachment(context.Background(), "m-esc", "BADB64", io.Discard); err == nil {
		t.Fatal("expected decode error")
	} else if !strings.Contains(strings.ToLower(err.Error()), "base64") && !strings.Contains(err.Error(), "illegal") && !strings.Contains(err.Error(), "decode") {
		t.Fatalf("decode err %v", err)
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
