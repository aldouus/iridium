package mail

import (
	"context"
	"encoding/base64"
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
}
