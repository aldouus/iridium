package mail

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReplyAllExcludesSelf(t *testing.T) {
	th := Thread{
		Sender: "Ada Lovelace <ada@x>",
		To:     "You <you@local>, Bob <bob@y>",
		Cc:     "Cara <cara@z>",
	}
	to, cc := Reply([]string{"you@local"}, th, true)
	if !hasEmail(to, "ada@x") || hasEmail(to, "you@local") || hasEmail(to, "bob@y") {
		t.Fatalf("to %q", to)
	}
	if !hasEmail(cc, "bob@y") || !hasEmail(cc, "cara@z") || hasEmail(cc, "you@local") || hasEmail(cc, "ada@x") {
		t.Fatalf("cc %q", cc)
	}
}

func TestReplyUsesReplyTo(t *testing.T) {
	th := Thread{Sender: "Ada <ada@x>", ReplyTo: "Ada <ada-reply@x>"}
	to, cc := Reply(nil, th, false)
	if !hasEmail(to, "ada-reply@x") || hasEmail(to, "ada@x") || cc != "" {
		t.Fatalf("to %q cc %q", to, cc)
	}
}

func TestReplyToSelfUsesOriginalTo(t *testing.T) {
	th := Thread{
		Sender: "You <you@local>",
		To:     "Bob <bob@y>",
		Cc:     "You <you@local>, Cara <cara@z>",
	}
	to, cc := Reply([]string{"you@local"}, th, true)
	if !hasEmail(to, "bob@y") || hasEmail(to, "you@local") {
		t.Fatalf("to %q", to)
	}
	if !hasEmail(cc, "cara@z") || hasEmail(cc, "you@local") {
		t.Fatalf("cc %q", cc)
	}
}

func TestSubjectPrefixes(t *testing.T) {
	if got := Subject("Notes", false); got != "Re: Notes" {
		t.Fatalf("%q", got)
	}
	if got := Subject("Re: Notes", false); got != "Re: Notes" {
		t.Fatalf("%q", got)
	}
	if got := Subject("Notes", true); got != "Fwd: Notes" {
		t.Fatalf("%q", got)
	}
	if got := Subject("Fwd: Notes", true); got != "Fwd: Notes" {
		t.Fatalf("%q", got)
	}
}

func TestBuildRawThreadsAndStripsNewlines(t *testing.T) {
	raw, err := BuildRaw(SendReq{
		From:        "You <you@local>",
		To:          "Ada <ada@x>",
		Cc:          "Bob <bob@y>",
		Subject:     "Re: Notes\r\nBcc: evil@x",
		Body:        "looks good",
		InReplyTo:   "m1@x",
		References:  "<root@x>",
		Attachments: []Attachment{{Filename: "note.txt", Mime: "text/plain", Data: []byte("hi")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if strings.Contains(s, "\nBcc:") || strings.Contains(s, "\r\nBcc:") {
		t.Fatalf("header injection:\n%s", s)
	}
	for _, want := range []string{
		"From: You <you@local>",
		"To: Ada <ada@x>",
		"Cc: Bob <bob@y>",
		"Subject: Re: Notes",
		"In-Reply-To: <m1@x>",
		"References: <root@x> <m1@x>",
		"text/plain",
		"text/html",
		"looks good",
		"note.txt",
		"multipart/mixed",
		"multipart/alternative",
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %q\n%s", want, s)
		}
	}
}

func TestBuildRawInlineImage(t *testing.T) {
	raw, err := BuildRaw(SendReq{
		To:   "Ada <ada@x>",
		Body: "see this",
		Attachments: []Attachment{{
			Filename: "pic.png",
			Mime:     "image/png",
			Data:     []byte{1, 2, 3, 4},
			Inline:   true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	if !strings.Contains(s, "multipart/related") || !strings.Contains(s, "cid:img1@iridium") || !strings.Contains(s, "Content-Id: <img1@iridium>") {
		t.Fatalf("%s", s)
	}
}

func TestHTMLOnlyDoesNotFallThroughToSnippet(t *testing.T) {
	html := "<p>Hello <b>there</b></p>"
	raw := `{
	  "id": "t1",
	  "snippet": "snippet text",
	  "messages": [{
	    "id": "m1",
	    "snippet": "snippet text",
	    "labelIds": ["UNREAD"],
	    "payload": {
	      "mimeType": "multipart/mixed",
	      "headers": [
	        {"name": "From", "value": "Ada Lovelace <ada@x>"},
	        {"name": "To", "value": "You <you@local>, Bob <bob@y>"},
	        {"name": "Cc", "value": "Cara <cara@z>"},
	        {"name": "Subject", "value": "Notes"},
	        {"name": "Message-ID", "value": "<m1@x>"},
	        {"name": "References", "value": "<root@x>"},
	        {"name": "Reply-To", "value": "Ada <ada-reply@x>"}
	      ],
	      "parts": [
	        {
	          "mimeType": "multipart/alternative",
	          "parts": [
	            {"mimeType": "text/html", "body": {"data": "` + b64(html) + `"}}
	          ]
	        },
	        {
	          "mimeType": "image/png",
	          "filename": "pic.png",
	          "headers": [{"name": "Content-ID", "value": "<pic@x>"}],
	          "body": {"attachmentId": "att1", "size": 4, "data": "` + b64("png!") + `"}
	        }
	      ]
	    }
	  }]
	}`
	th, err := DecodeThread([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(th.Body, "Hello there") {
		t.Fatalf("body %q", th.Body)
	}
	if strings.Contains(th.Body, "snippet text") {
		t.Fatalf("fell through to snippet: %q", th.Body)
	}
	if th.MessageID != "<m1@x>" || th.References != "<root@x>" || th.ReplyTo != "Ada <ada-reply@x>" {
		t.Fatalf("headers %+v", th)
	}
	if th.LastFrom == "" || !th.Unread {
		t.Fatalf("last/unread %+v", th)
	}
	if len(th.Attachments) != 1 || th.Attachments[0].Filename != "pic.png" || th.Attachments[0].APIID != "att1" || string(th.Attachments[0].Data) != "png!" {
		t.Fatalf("atts %+v", th.Attachments)
	}
	to, cc := Reply([]string{"you@local"}, th, true)
	if !hasEmail(to, "ada-reply@x") {
		t.Fatalf("reply-to not used: %q", to)
	}
	if !hasEmail(cc, "bob@y") || !hasEmail(cc, "cara@z") || hasEmail(cc, "you@local") {
		t.Fatalf("cc %q", cc)
	}
}

func TestPasteDataURLAndPath(t *testing.T) {
	png := []byte{0x89, 'P', 'N', 'G'}
	text := "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
	got := AttachmentsFromPaste(text)
	if len(got) != 1 || got[0].Filename != "pasted.png" || !got[0].Inline || string(got[0].Data) != string(png) {
		t.Fatalf("%+v", got)
	}
	if AttachmentsFromPaste("hello ada@x") != nil {
		t.Fatal("prose was treated as a file")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(path, png, 0o600); err != nil {
		t.Fatal(err)
	}
	got = AttachmentsFromPaste(path)
	if len(got) != 1 || got[0].Filename != "shot.png" || !got[0].Inline {
		t.Fatalf("%+v", got)
	}
}

func b64(s string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

func hasEmail(header, email string) bool {
	for _, a := range ParseList(header) {
		if strings.EqualFold(a.Email, email) {
			return true
		}
	}
	return false
}

func TestMatchContacts(t *testing.T) {
	threads := []Thread{{
		Sender: "Ada Lovelace <ada@analytical.engine>",
		To:     "You <you@local>, Bob <bob@y>",
	}}
	got := Contacts(threads, []string{"you@local"})
	if len(MatchContacts(got, "ada", 5)) != 1 || len(MatchContacts(got, "bob", 5)) != 1 {
		t.Fatalf("%+v", got)
	}
	if len(MatchContacts(got, "you", 5)) != 0 {
		t.Fatal("self should be excluded")
	}
}
