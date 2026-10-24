package mail

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := u.dialer(ctx); err != nil {
		return "", err
	}
	return u.HTTP, nil
}

func (u Unsub) dialer(ctx context.Context) (*unsubDialer, error) {
	d := &unsubDialer{}
	if err := d.vet(ctx, u); err != nil {
		return nil, err
	}
	return d, nil
}

type unsubDialer struct {
	host   string
	port   string
	ips    []net.IP
	lookup func(context.Context, string) ([]net.IP, error)
}

func (d *unsubDialer) vet(ctx context.Context, u Unsub) error {
	if !u.OneClick() {
		return fmt.Errorf("not one-click")
	}
	if u.HTTP == "" {
		return fmt.Errorf("no https unsubscribe")
	}
	p, err := url.Parse(u.HTTP)
	if err != nil || p.Host == "" {
		return fmt.Errorf("bad unsubscribe url")
	}
	if p.Scheme != "https" {
		return fmt.Errorf("unsubscribe: need https")
	}
	host := d.norm(p.Hostname())
	if host == "" || d.blockedName(host) {
		return fmt.Errorf("unsubscribe: blocked host")
	}
	port := p.Port()
	if port == "" {
		port = "443"
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		if d.blockedIP(ip) {
			return fmt.Errorf("unsubscribe: blocked host")
		}
		ips = []net.IP{ip}
	} else {
		resolved, err := d.lookupIP(ctx, host)
		if err != nil || len(resolved) == 0 {
			return fmt.Errorf("unsubscribe: blocked host")
		}
		for _, ip := range resolved {
			if d.blockedIP(ip) {
				return fmt.Errorf("unsubscribe: blocked host")
			}
		}
		ips = resolved
	}
	d.host = host
	d.port = port
	d.ips = ips
	return nil
}

func (d *unsubDialer) lookupIP(ctx context.Context, host string) ([]net.IP, error) {
	if d.lookup != nil {
		return d.lookup(ctx, host)
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		if a.IP != nil {
			out = append(out, a.IP)
		}
	}
	return out, nil
}

func (d *unsubDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if d.norm(host) != d.host || port != d.port {
		return nil, fmt.Errorf("unsubscribe: blocked host")
	}
	var last error
	for _, ip := range d.ips {
		if d.blockedIP(ip) {
			last = fmt.Errorf("unsubscribe: blocked host")
			continue
		}
		c, err := (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	if last == nil {
		return nil, fmt.Errorf("unsubscribe: blocked host")
	}
	return nil, last
}

func (d *unsubDialer) client(base *http.Client) *http.Client {
	var c http.Client
	if base != nil {
		c = *base
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error {
		return fmt.Errorf("unsubscribe: redirect refused")
	}
	var tr http.RoundTripper
	if base != nil {
		tr = base.Transport
	}
	switch t := tr.(type) {
	case *http.Transport:
		cloned := t.Clone()
		cloned.DialContext = d.DialContext
		c.Transport = cloned
	case nil:
		cloned := http.DefaultTransport.(*http.Transport).Clone()
		cloned.DialContext = d.DialContext
		c.Transport = cloned
	}
	return &c
}

func (d *unsubDialer) norm(host string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
}

func (d *unsubDialer) blockedName(host string) bool {
	switch d.norm(host) {
	case "localhost", "ip6-localhost", "ip6-loopback":
		return true
	}
	return false
}

func (d *unsubDialer) blockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return true
	}
	return false
}
