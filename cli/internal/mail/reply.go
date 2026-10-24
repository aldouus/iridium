package mail

import (
	"net/mail"
	"strings"
)

const DemoOwner = "you@local"

func HeaderLine(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

func (r SendReq) Clean() SendReq {
	r.To = HeaderLine(r.To)
	r.Cc = HeaderLine(r.Cc)
	r.Subject = HeaderLine(r.Subject)
	r.ThreadID = HeaderLine(r.ThreadID)
	return r
}

type Mailbox struct {
	Name    string
	Address string
}

func (m Mailbox) spec() string {
	return strings.ToLower(strings.TrimSpace(m.Address))
}

func (m Mailbox) owner(owner string) bool {
	if m.Address == "" || owner == "" {
		return false
	}
	return strings.EqualFold(m.Address, owner)
}

func (m Mailbox) String() string {
	a := mail.Address{Name: HeaderLine(m.Name), Address: HeaderLine(m.Address)}
	if a.Address == "" {
		return HeaderLine(m.Name)
	}
	return a.String()
}

type Mailboxes struct {
	items []Mailbox
}

func ParseMailboxes(raw string) Mailboxes {
	var out Mailboxes
	raw = HeaderLine(raw)
	if raw == "" {
		return out
	}
	list, err := mail.ParseAddressList(raw)
	if err != nil {
		if a, err := mail.ParseAddress(raw); err == nil {
			out.add(Mailbox{Name: a.Name, Address: a.Address})
		}
		return out
	}
	for _, a := range list {
		if a == nil {
			continue
		}
		out.add(Mailbox{Name: a.Name, Address: a.Address})
	}
	return out
}

func (a *Mailboxes) add(m Mailbox) {
	if m.Name == "" && m.Address == "" {
		return
	}
	key := m.spec()
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(m.Name))
	}
	for _, have := range a.items {
		haveKey := have.spec()
		if haveKey == "" {
			haveKey = strings.ToLower(strings.TrimSpace(have.Name))
		}
		if key != "" && key == haveKey {
			return
		}
	}
	a.items = append(a.items, m)
}

func (a *Mailboxes) addAll(other Mailboxes) {
	for _, m := range other.items {
		a.add(m)
	}
}

func (a Mailboxes) withoutOwner(owner string) Mailboxes {
	var out Mailboxes
	for _, m := range a.items {
		if m.owner(owner) {
			continue
		}
		out.add(m)
	}
	return out
}

func (a Mailboxes) minus(other Mailboxes) Mailboxes {
	seen := map[string]bool{}
	for _, m := range other.items {
		if k := m.spec(); k != "" {
			seen[k] = true
		}
	}
	var out Mailboxes
	for _, m := range a.items {
		if k := m.spec(); k != "" && seen[k] {
			continue
		}
		out.add(m)
	}
	return out
}

func (a Mailboxes) String() string {
	parts := make([]string, 0, len(a.items))
	for _, m := range a.items {
		if s := m.String(); s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, ", ")
}

func (a Mailboxes) hasOwner(owner string) bool {
	for _, m := range a.items {
		if m.owner(owner) {
			return true
		}
	}
	return false
}

func ReplyRecipients(msg Message, owner string, replyAll bool) (to, cc string) {
	from := ParseMailboxes(msg.From)
	destTo := ParseMailboxes(msg.To)
	destCc := ParseMailboxes(msg.Cc)
	own := from.hasOwner(owner)
	if !replyAll {
		if own {
			return destTo.withoutOwner(owner).String(), ""
		}
		return from.withoutOwner(owner).String(), ""
	}
	var toList Mailboxes
	if !own {
		toList.addAll(from)
	}
	toList.addAll(destTo)
	toList = toList.withoutOwner(owner)
	ccList := destCc.withoutOwner(owner).minus(toList)
	return toList.String(), ccList.String()
}

func (m Message) CardText() string {
	body := strings.TrimSpace(m.Body)
	quote := strings.TrimSpace(m.Quote)
	switch {
	case body != "" && quote != "":
		return body + "\n\n" + quote
	case quote != "":
		return quote
	default:
		return body
	}
}

func DisplayName(raw string) string {
	list := ParseMailboxes(raw)
	if len(list.items) == 0 {
		return strings.TrimSpace(HeaderLine(raw))
	}
	m := list.items[0]
	if m.Name != "" {
		return m.Name
	}
	if m.Address != "" {
		return m.Address
	}
	return strings.TrimSpace(HeaderLine(raw))
}
