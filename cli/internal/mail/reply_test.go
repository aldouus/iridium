package mail

import (
	"net/mail"
	"strings"
	"testing"
)

func TestReplyRecipients(t *testing.T) {
	owner := DemoOwner
	tests := []struct {
		name string
		msg  Message
		all  bool
		to   []string
		cc   []string
		ban  []string
	}{
		{
			name: "reply-all drops owner keeps quoted-comma cc",
			msg: Message{
				From: `Ada Lovelace <ada@local>`,
				To:   `you@local, Ada Lovelace <ada@local>`,
				Cc:   `"Hopper, Grace" <grace@local>, you@local`,
			},
			all: true,
			to:  []string{"ada@local"},
			cc:  []string{"grace@local"},
			ban: []string{"you@local", "evil@x.com"},
		},
		{
			name: "own-card reply uses original to",
			msg: Message{
				From: `You <you@local>`,
				To:   `Ada Lovelace <ada@local>`,
			},
			to:  []string{"ada@local"},
			ban: []string{"you@local"},
		},
		{
			name: "CRLF does not inject bcc",
			msg: Message{
				From: "Ada Lovelace <ada@local>\nBcc: evil@x.com",
				To:   "you@local",
			},
			all: true,
			to:  []string{"ada@local"},
			ban: []string{"evil@x.com", "Bcc:"},
		},
		{
			name: "dedupe mailbox by addr-spec",
			msg: Message{
				From: `Ada <ada@local>`,
				To:   `Ada Lovelace <ada@local>, you@local`,
			},
			all: true,
			to:  []string{"ada@local"},
		},
		{
			name: "cc omits owner and anyone already in to",
			msg: Message{
				From: `Ada <ada@local>`,
				To:   `grace@local, you@local`,
				Cc:   `grace@local, other@local, you@local`,
			},
			all: true,
			to:  []string{"ada@local", "grace@local"},
			cc:  []string{"other@local"},
			ban: []string{"you@local"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			to, cc := ReplyRecipients(tt.msg, owner, tt.all)
			gotTo := specs(to)
			gotCc := specs(cc)
			if !sameSpecs(gotTo, tt.to) {
				t.Fatalf("to %q → %v want %v", to, gotTo, tt.to)
			}
			if !sameSpecs(gotCc, tt.cc) {
				t.Fatalf("cc %q → %v want %v", cc, gotCc, tt.cc)
			}
			blob := to + "\n" + cc
			for _, b := range tt.ban {
				if strings.Contains(blob, b) {
					t.Fatalf("banned %q in %q", b, blob)
				}
			}
		})
	}
}

func specs(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	list, err := mail.ParseAddressList(s)
	if err != nil {
		return []string{s}
	}
	var out []string
	for _, a := range list {
		out = append(out, strings.ToLower(a.Address))
	}
	return out
}

func sameSpecs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[string]int{}
	for _, g := range got {
		seen[g]++
	}
	for _, w := range want {
		seen[w]--
		if seen[w] < 0 {
			return false
		}
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}
