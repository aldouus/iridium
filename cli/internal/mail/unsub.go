package mail

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

type Unsub struct {
	HTTP   string
	MailTo string
	Post   string
}

func ParseUnsub(listUnsub, listUnsubPost string) Unsub {
	u := Unsub{Post: strings.TrimSpace(listUnsubPost)}
	var httpFallback string
	for _, raw := range angleURIs(listUnsub) {
		raw = strings.TrimSpace(raw)
		low := strings.ToLower(raw)
		switch {
		case strings.HasPrefix(low, "mailto:"):
			if u.MailTo != "" {
				continue
			}
			u.MailTo = strings.TrimSpace(raw[len("mailto:"):])
			if i := strings.IndexByte(u.MailTo, '?'); i >= 0 {
				u.MailTo = u.MailTo[:i]
			}
		case strings.HasPrefix(low, "https://"):
			if u.HTTP == "" {
				u.HTTP = raw
			}
		case strings.HasPrefix(low, "http://"):
			if httpFallback == "" {
				httpFallback = raw
			}
		}
	}
	if u.HTTP == "" {
		u.HTTP = httpFallback
	}
	return u
}

func angleURIs(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		start := strings.IndexByte(s[i:], '<')
		if start < 0 {
			break
		}
		start += i
		end := strings.IndexByte(s[start:], '>')
		if end < 0 {
			break
		}
		end += start
		out = append(out, s[start+1:end])
		i = end + 1
	}
	return out
}

func (u Unsub) Empty() bool {
	return u.HTTP == "" && u.MailTo == ""
}

func (u Unsub) OneClick() bool {
	return u.Post == "List-Unsubscribe=One-Click"
}

func (u Unsub) MailToOnly() bool {
	return u.HTTP == "" && u.MailTo != ""
}

func (u Unsub) Host() string {
	if u.HTTP != "" {
		if p, err := url.Parse(u.HTTP); err == nil {
			return p.Hostname()
		}
	}
	if u.MailTo != "" {
		if i := strings.LastIndexByte(u.MailTo, '@'); i >= 0 {
			return u.MailTo[i+1:]
		}
	}
	return ""
}

func (u Unsub) SafePOST() (string, error) {
	if !u.OneClick() {
		return "", fmt.Errorf("not one-click")
	}
	if u.HTTP == "" {
		return "", fmt.Errorf("no https unsubscribe")
	}
	p, err := url.Parse(u.HTTP)
	if err != nil || p.Host == "" {
		return "", fmt.Errorf("bad unsubscribe url")
	}
	if p.Scheme != "https" {
		return "", fmt.Errorf("unsubscribe: need https")
	}
	host := p.Hostname()
	if host == "localhost" {
		return "", fmt.Errorf("unsubscribe: blocked host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return "", fmt.Errorf("unsubscribe: blocked host")
		}
	}
	return u.HTTP, nil
}
