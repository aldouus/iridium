package mail

import (
	"fmt"
	"mime"
	netmail "net/mail"
	"strings"
)

func (r SendReq) RFC822() (string, error) {
	if hasHeaderCTL(r.To) || hasHeaderCTL(r.Cc) || hasHeaderCTL(r.Subject) || hasHeaderCTL(r.InReplyTo) || hasHeaderCTL(r.References) {
		return "", fmt.Errorf("invalid header")
	}
	var b strings.Builder
	if strings.TrimSpace(r.To) != "" {
		to, err := formatAddrs(r.To)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "To: %s\r\n", to)
	}
	if strings.TrimSpace(r.Cc) != "" {
		cc, err := formatAddrs(r.Cc)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "Cc: %s\r\n", cc)
	}
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", r.Subject))
	if r.InReplyTo != "" {
		fmt.Fprintf(&b, "In-Reply-To: %s\r\n", r.InReplyTo)
	}
	if r.References != "" {
		fmt.Fprintf(&b, "References: %s\r\n", r.References)
	}
	fmt.Fprintf(&b, "MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s", r.Body)
	return b.String(), nil
}

func formatAddrs(s string) (string, error) {
	addrs, err := netmail.ParseAddressList(s)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if a == nil || strings.TrimSpace(a.Address) == "" {
			continue
		}
		parts = append(parts, a.String())
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("invalid header")
	}
	return strings.Join(parts, ", "), nil
}

func hasHeaderCTL(s string) bool {
	return strings.ContainsAny(s, "\r\n\x00")
}

type Recipients struct {
	To string
	Cc string
}

func (t Thread) ReplyTo(me string, replyAll bool) Recipients {
	me = strings.ToLower(strings.TrimSpace(me))
	from := realAddrs(t.Sender)
	replyTo := realAddrs(t.ReplyToHeader)
	toHdr := realAddrs(t.To)
	if !replyAll {
		if ownerFrom(from, me) {
			return Recipients{To: joinAddrs(toHdr)}
		}
		if len(replyTo) > 0 {
			return Recipients{To: joinAddrs(dropMe(replyTo, me))}
		}
		return Recipients{To: joinAddrs(dropMe(from, me))}
	}
	seen := map[string]bool{}
	if me != "" {
		seen[me] = true
	}
	start := from
	if len(replyTo) > 0 {
		start = replyTo
	} else if ownerFrom(from, me) {
		start = toHdr
	}
	var to, cc []*netmail.Address
	for _, a := range append(start, toHdr...) {
		if skipAddr(seen, a) {
			continue
		}
		to = append(to, a)
	}
	for _, a := range realAddrs(t.Cc) {
		if skipAddr(seen, a) {
			continue
		}
		cc = append(cc, a)
	}
	return Recipients{To: joinAddrs(to), Cc: joinAddrs(cc)}
}

func ownerFrom(from []*netmail.Address, me string) bool {
	if me == "" {
		return false
	}
	for _, a := range from {
		if strings.ToLower(strings.TrimSpace(a.Address)) == me {
			return true
		}
	}
	return false
}

func realAddrs(s string) []*netmail.Address {
	var out []*netmail.Address
	for _, a := range parseAddrs(s) {
		if a != nil && strings.TrimSpace(a.Address) != "" {
			out = append(out, a)
		}
	}
	return out
}

func parseAddrs(s string) []*netmail.Address {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	if addrs, err := netmail.ParseAddressList(s); err == nil {
		return addrs
	}
	if a, err := netmail.ParseAddress(s); err == nil {
		return []*netmail.Address{a}
	}
	return nil
}

func skipAddr(seen map[string]bool, a *netmail.Address) bool {
	if a == nil {
		return true
	}
	key := strings.ToLower(strings.TrimSpace(a.Address))
	if key == "" || seen[key] {
		return true
	}
	seen[key] = true
	return false
}

func dropMe(addrs []*netmail.Address, me string) []*netmail.Address {
	seen := map[string]bool{}
	if me != "" {
		seen[me] = true
	}
	var out []*netmail.Address
	for _, a := range addrs {
		if skipAddr(seen, a) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func joinAddrs(addrs []*netmail.Address) string {
	parts := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if a == nil || strings.TrimSpace(a.Address) == "" {
			continue
		}
		parts = append(parts, a.String())
	}
	return strings.Join(parts, ", ")
}
