package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/net/idna"
)

type Unsub struct {
	HTTP     string
	MailTo   string
	MailSubj string
	Post     string
}

func ParseUnsub(listUnsub, listUnsubPost string) Unsub {
	u := Unsub{Post: strings.TrimSpace(listUnsubPost)}
	for _, raw := range angleURIs(listUnsub) {
		raw = strings.TrimSpace(raw)
		low := strings.ToLower(raw)
		switch {
		case strings.HasPrefix(low, "mailto:"):
			if u.MailTo != "" {
				continue
			}
			addr, subj, err := parseMailto(raw)
			if err != nil || addr == "" {
				continue
			}
			u.MailTo, u.MailSubj = addr, subj
		case strings.HasPrefix(low, "https://"):
			if u.HTTP == "" {
				u.HTTP = raw
			}
		}
	}
	return u
}

func parseMailto(raw string) (string, string, error) {
	p, err := url.Parse(raw)
	if err != nil {
		return "", "", err
	}
	addr := p.Opaque
	if addr == "" {
		addr = strings.TrimPrefix(p.Path, "/")
	}
	if i := strings.IndexByte(addr, '?'); i >= 0 {
		addr = addr[:i]
	}
	addr, err = url.PathUnescape(addr)
	if err != nil {
		return "", "", err
	}
	addr = strings.TrimSpace(addr)
	subj, _ := url.QueryUnescape(p.Query().Get("subject"))
	return addr, strings.TrimSpace(subj), nil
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

func (u Unsub) OneClick() bool {
	return u.Post == "List-Unsubscribe=One-Click"
}

func (u Unsub) OffersPOST() bool {
	if !u.OneClick() || u.HTTP == "" {
		return false
	}
	p, err := url.Parse(u.HTTP)
	return err == nil && p.Scheme == "https" && p.Host != ""
}

func (u Unsub) OffersMailto() bool {
	return !u.OffersPOST() && u.MailTo != ""
}

func (u Unsub) Empty() bool {
	return !u.OffersPOST() && !u.OffersMailto()
}

func (u Unsub) MailToOnly() bool {
	return u.OffersMailto()
}

func (u Unsub) Host() string {
	if u.OffersPOST() {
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

func (u Unsub) sameHost(other string) bool {
	var d unsubDialer
	a, err := d.asciiHost(u.Host())
	if err != nil {
		return false
	}
	b, err := d.asciiHost(other)
	if err != nil {
		return false
	}
	return a != "" && a == b
}

func (u Unsub) POST(ctx context.Context) error {
	d := &unsubDialer{lookup: unsubLookup, dial: unsubDial, tls: unsubTLS}
	if err := d.vet(ctx, u); err != nil {
		return err
	}
	return d.doPOST(ctx, u.HTTP)
}

var (
	unsubLookup func(context.Context, string) ([]net.IP, error)
	unsubDial   func(context.Context, string, string) (net.Conn, error)
	unsubTLS    *tls.Config
)

type unsubDialer struct {
	host   string
	port   string
	ips    []net.IP
	lookup func(context.Context, string) ([]net.IP, error)
	dial   func(context.Context, string, string) (net.Conn, error)
	tls    *tls.Config
}

func (d *unsubDialer) vet(ctx context.Context, u Unsub) error {
	if !u.OffersPOST() {
		return fmt.Errorf("not one-click")
	}
	p, err := url.Parse(u.HTTP)
	if err != nil || p.Host == "" {
		return fmt.Errorf("bad unsubscribe url")
	}
	host, err := d.asciiHost(p.Hostname())
	if err != nil || host == "" || d.blockedName(host) {
		return fmt.Errorf("unsubscribe: blocked host")
	}
	port := p.Port()
	if port == "" {
		port = "443"
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		if !d.public(ip) {
			return fmt.Errorf("unsubscribe: blocked host")
		}
		ips = []net.IP{ip}
	} else {
		resolved, err := d.lookupIP(ctx, host)
		if err != nil || len(resolved) == 0 {
			return fmt.Errorf("unsubscribe: blocked host")
		}
		for _, ip := range resolved {
			if !d.public(ip) {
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
	ascii, err := d.asciiHost(host)
	if err != nil || ascii != d.host || port != d.port {
		return nil, fmt.Errorf("unsubscribe: blocked host")
	}
	var last error
	for _, ip := range d.ips {
		if !d.public(ip) {
			last = fmt.Errorf("unsubscribe: blocked host")
			continue
		}
		dctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		c, err := d.dialIP(dctx, network, net.JoinHostPort(ip.String(), port))
		cancel()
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

func (d *unsubDialer) dialIP(ctx context.Context, network, addr string) (net.Conn, error) {
	if d.dial != nil {
		return d.dial(ctx, network, addr)
	}
	return (&net.Dialer{}).DialContext(ctx, network, addr)
}

func (d *unsubDialer) doPOST(ctx context.Context, rawURL string) error {
	timeout := 60 * time.Second
	if dl, ok := ctx.Deadline(); ok {
		timeout = time.Until(dl)
		if timeout <= 0 {
			return ctx.Err()
		}
	}
	cli := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return fmt.Errorf("unsubscribe: redirect refused")
		},
		Transport: &http.Transport{
			Proxy:             nil,
			DialContext:       d.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   d.tls,
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("unsubscribe: %s", res.Status)
	}
	return nil
}

func (d *unsubDialer) asciiHost(host string) (string, error) {
	h := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if h == "" {
		return "", fmt.Errorf("empty host")
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.String(), nil
	}
	return idna.Lookup.ToASCII(h)
}

func (d *unsubDialer) blockedName(host string) bool {
	h := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	switch h {
	case "localhost", "ip6-localhost", "ip6-loopback":
		return true
	}
	return false
}

func (d *unsubDialer) public(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if v4 := d.embedded4(ip); v4 != nil {
		return d.unicast4(v4)
	}
	return d.unicast6(ip)
}

func (d *unsubDialer) embedded4(ip net.IP) net.IP {
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	p := ip.To16()
	if p == nil {
		return nil
	}
	if p[0] == 0x00 && p[1] == 0x64 && p[2] == 0xff && p[3] == 0x9b && p[4] == 0x00 && (p[5] == 0x00 || p[5] == 0x01) {
		return net.IPv4(p[12], p[13], p[14], p[15])
	}
	if p[0] == 0x20 && p[1] == 0x02 {
		return net.IPv4(p[2], p[3], p[4], p[5])
	}
	return nil
}

func (d *unsubDialer) unicast4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil || !v4.IsGlobalUnicast() || v4.IsPrivate() {
		return false
	}
	if v4[0] == 0 {
		return false
	}
	if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return false
	}
	return true
}

func (d *unsubDialer) unicast6(ip net.IP) bool {
	if ip == nil || ip.To4() != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	p := ip.To16()
	if p != nil && p[0] == 0xfe && p[1]&0xc0 == 0xc0 {
		return false
	}
	return true
}
