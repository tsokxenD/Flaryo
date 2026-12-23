package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Rule struct {
	Host       string `json:"host"`
	Subdomains bool   `json:"subdomains"`
}

func hostName(s string) (string, error) {
	s = strings.TrimSuffix(strings.ToLower(s), ".")
	if len(s) > 253 || !strings.Contains(s, ".") {
		return "", errors.New("Нужен домен, например example.org.")
	}
	if _, e := netip.ParseAddr(s); e == nil {
		return "", errors.New("Для правила укажи домен, не IP.")
	}
	for _, p := range strings.Split(s, ".") {
		if len(p) == 0 || len(p) > 63 || p[0] == '-' || p[len(p)-1] == '-' {
			return "", errors.New("Некорректное имя домена.")
		}
		for _, c := range p {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", errors.New("Укажи домен латиницей или его ASCII-форму.")
			}
		}
	}
	if strings.HasSuffix(s, ".local") || strings.HasSuffix(s, ".localhost") || strings.HasSuffix(s, ".home.arpa") {
		return "", errors.New("Локальные адреса не поддерживаются.")
	}
	return s, nil
}
func webURL(s string) (*url.URL, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	if len(s) > 2048 || strings.ContainsAny(s, "\r\n\t\\") {
		return nil, errors.New("Некорректный HTTPS-адрес.")
	}
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Port() != "" && u.Port() != "443" {
		return nil, errors.New("Укажи HTTPS-адрес без логина и с обычным портом.")
	}
	host, e := hostName(u.Hostname())
	if e != nil {
		return nil, e
	}
	u.Host = host
	return u, nil
}
func matchRule(rules []Rule, h string) bool {
	h, e := hostName(h)
	if e != nil {
		return false
	}
	for _, x := range rules {
		if h == x.Host || x.Subdomains && strings.HasSuffix(h, "."+x.Host) {
			return true
		}
	}
	return false
}

type dialFunc func(context.Context, string) (net.Conn, error)
type upstreamFunc func(context.Context, int, string) (net.Conn, error)
type connection struct {
	httpCancel          context.CancelFunc
	httpPeer, httpLocal net.Addr
	browser, target     net.Conn
	tor                 bool
	host                string
	system              bool // System proxy tunnels, not legacy test windows.
	media               bool // Restricted direct TURN TCP flow.
}

func (c *connection) peerTuple() (net.Addr, net.Addr) {
	if c.browser != nil {
		return c.browser.RemoteAddr(), c.browser.LocalAddr()
	}
	return c.httpPeer, c.httpLocal
}
func (c *connection) stop() {
	if c.httpCancel != nil {
		c.httpCancel()
	}
	if c.browser != nil {
		_ = c.browser.Close()
	}
	if c.target != nil {
		_ = c.target.Close()
	}
}

type relay struct {
	mu                  sync.Mutex
	rules               []Rule
	exclusions          []Rule
	directApps          []string
	port                int
	generation          uint64
	streams             map[*connection]struct{}
	dialDirect          dialFunc
	resolveApp          func(remote, local string, exempt []string) bool // Optional test injection.
	resolveDiscordMedia func(remote, local string, exempt []string) bool
	traffic             routeCounters
	dialTor             upstreamFunc
	limit               chan struct{}
}

func newRelay() *relay {
	return &relay{streams: make(map[*connection]struct{}), dialDirect: publicTCP, dialTor: viaSOCKS, limit: make(chan struct{}, 96)}
}
func (r *relay) setRules(v []Rule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules = append([]Rule(nil), v...)
	r.generation++
	for c := range r.streams {
		c.stop()
		delete(r.streams, c)
	}
}
func (r *relay) setPort(p int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p == r.port {
		return
	}
	r.port = p
	r.generation++
	for c := range r.streams {
		if c.tor {
			c.stop()
			delete(r.streams, c)
		}
	}
}
func (r *relay) shutdown() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.port = 0
	r.generation++
	for c := range r.streams {
		c.stop()
		delete(r.streams, c)
	}
}
func (r *relay) handler(allTor bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		// A normal cross-origin HTTP request cannot use this loopback listener as a gateway.
		if q.Method != http.MethodConnect || q.URL.Host == "" || q.URL.User != nil || q.URL.Path != "" {
			http.Error(w, "Emberlane accepts browser HTTPS connections only.", http.StatusUpgradeRequired)
			return
		}
		h, p, e := net.SplitHostPort(q.URL.Host)
		h, he := hostName(h)
		if e != nil || he != nil || p != "443" {
			http.Error(w, "Use a public HTTPS domain on port 443.", http.StatusForbidden)
			return
		}
		select {
		case r.limit <- struct{}{}:
			defer func() { <-r.limit }()
		default:
			http.Error(w, "Too many connections.", 429)
			return
		}
		r.mu.Lock()
		port, gen, useTor := r.port, r.generation, allTor || matchRule(r.rules, h)
		r.mu.Unlock()
		if useTor && port == 0 {
			http.Error(w, "The proxy is not ready. Direct fallback is off.", 503)
			return
		}
		ctx, cancel := context.WithTimeout(q.Context(), 12*time.Second)
		defer cancel()
		addr := net.JoinHostPort(h, "443")
		var tcp net.Conn
		if useTor {
			tcp, e = r.dialTor(ctx, port, addr)
		} else {
			tcp, e = r.dialDirect(ctx, addr)
		}
		if e != nil {
			if useTor {
				http.Error(w, "The proxy route is unavailable. Direct fallback is off.", 502)
			} else {
				http.Error(w, "Direct HTTPS connection unavailable.", 502)
			}
			return
		}
		defer tcp.Close()
		r.mu.Lock()
		if r.generation != gen {
			r.mu.Unlock()
			http.Error(w, "Route changed; retry.", 503)
			return
		}
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			r.mu.Unlock()
			http.Error(w, "Proxy handshake unavailable.", 500)
			return
		}
		browser, buf, e := hijacker.Hijack()
		if e != nil {
			r.mu.Unlock()
			return
		}
		c := &connection{browser: browser, target: tcp, tor: useTor, host: h}
		r.streams[c] = struct{}{}
		r.mu.Unlock()
		defer func() { browser.Close(); r.mu.Lock(); delete(r.streams, c); r.mu.Unlock() }()
		_ = browser.SetDeadline(time.Time{})
		if _, e = buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); e != nil {
			return
		}
		if e = buf.Flush(); e != nil {
			return
		}
		done := make(chan struct{}, 1)
		go func() { _, _ = io.Copy(browser, tcp); browser.Close(); tcp.Close(); done <- struct{}{} }()
		_, _ = io.Copy(tcp, buf.Reader)
		tcp.Close()
		browser.Close()
		<-done
	})
}

// A site rule names a domain, but an app using the Windows proxy can also
// transmit a public IP literal. Do not pass ambiguous legacy IPv4 spellings
// (numeric hostnames, octal, hex, or shortened forms) to an OS/proxy resolver.
func proxyTargetHost(host string) (string, error) {
	if ip, e := netip.ParseAddr(host); e == nil {
		if !publicIP(ip) {
			return "", errors.New("nonpublic proxy destination")
		}
		return ip.Unmap().String(), nil
	}
	h, e := hostName(host)
	if e != nil {
		return "", e
	}
	last := h[strings.LastIndexByte(h, '.')+1:]
	if _, e := strconv.ParseUint(last, 10, 64); e == nil || len(strings.Trim(last, "0123456789")) == 0 {
		return "", errors.New("ambiguous numeric hostname")
	}
	if tail, ok := strings.CutPrefix(last, "0x"); ok && tail != "" && strings.Trim(tail, "0123456789abcdef") == "" {
		return "", errors.New("ambiguous IP notation")
	}
	return h, nil
}

func publicTCP(ctx context.Context, addr string) (net.Conn, error) {
	h, p, e := net.SplitHostPort(addr)
	if e != nil {
		return nil, e
	}
	h, e = proxyTargetHost(h)
	if e != nil {
		return nil, e
	}
	n := net.Dialer{
		Timeout: 8 * time.Second, KeepAlive: 30 * time.Second, FallbackDelay: 220 * time.Millisecond,
		// Use Go's dual-stack fallback and guard each actual OS-selected address
		// without a second DNS lookup. Returning an error aborts before connect.
		ControlContext: func(_ context.Context, network, address string, _ syscall.RawConn) error {
			dst, e := netip.ParseAddrPort(address)
			if e != nil || (network != "tcp4" && network != "tcp6") || !publicIP(dst.Addr()) {
				return errors.New("resolved address is not public")
			}
			return nil
		},
	}
	return n.DialContext(ctx, "tcp", net.JoinHostPort(h, p))
}

var disallowedIPs = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"), netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("100::/64"), netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"), netip.MustParsePrefix("fec0::/10"),
}

func publicIP(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range disallowedIPs {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

func socksTargetFrame(host string, port int) []byte {
	req := []byte{5, 1, 0}
	if ip, e := netip.ParseAddr(host); e == nil {
		ip = ip.Unmap()
		switch {
		case ip.Is4():
			a := ip.As4()
			req = append(req, 1)
			req = append(req, a[:]...)
		default:
			a := ip.As16()
			req = append(req, 4)
			req = append(req, a[:]...)
		}
	} else {
		req = append(req, 3, byte(len(host)))
		req = append(req, host...)
	}
	return append(req, byte(port>>8), byte(port))
}

func viaSOCKS(ctx context.Context, port int, target string) (net.Conn, error) {
	return viaSOCKSAuth(ctx, port, target, "", "")
}
func viaSOCKSAuth(ctx context.Context, port int, target, user, password string) (net.Conn, error) {
	if port < 1024 || port > 65535 {
		return nil, errors.New("invalid Tor listener")
	}
	h, p, e := net.SplitHostPort(target)
	if e != nil || len(h) > 253 || len(h) == 0 {
		return nil, errors.New("invalid SOCKS host")
	}
	n, e := strconv.Atoi(p)
	if e != nil || n < 1 || n > 65535 {
		return nil, errors.New("invalid SOCKS port")
	}
	d := net.Dialer{Timeout: 3 * time.Second}
	c, e := d.DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			c.Close()
		}
	}()
	if t, has := ctx.Deadline(); has {
		_ = c.SetDeadline(t)
	}
	method := byte(0)
	if user != "" {
		if len(user) > 255 || len(password) == 0 || len(password) > 255 {
			return nil, errors.New("invalid local SOCKS credentials")
		}
		method = 2
	}
	if _, e = c.Write([]byte{5, 1, method}); e != nil {
		return nil, e
	}
	b := make([]byte, 4)
	if _, e = io.ReadFull(c, b[:2]); e != nil || b[0] != 5 || b[1] != method {
		return nil, errors.New("SOCKS authentication failed")
	}
	if method == 2 {
		msg := append([]byte{1, byte(len(user))}, user...)
		msg = append(msg, byte(len(password)))
		msg = append(msg, password...)
		if _, e = c.Write(msg); e != nil {
			return nil, e
		}
		if _, e = io.ReadFull(c, b[:2]); e != nil || b[0] != 1 || b[1] != 0 {
			return nil, errors.New("SOCKS authentication failed")
		}
	}

	req := socksTargetFrame(h, n)
	if _, e = c.Write(req); e != nil {
		return nil, e
	}
	if _, e = io.ReadFull(c, b); e != nil || b[0] != 5 || b[1] != 0 || b[2] != 0 {
		return nil, errors.New("Proxy rejected the connection")
	}
	length := 0
	switch b[3] {
	case 1:
		length = 4
	case 4:
		length = 16
	case 3:
		if _, e = io.ReadFull(c, b[:1]); e != nil {
			return nil, e
		}
		length = int(b[0])
	default:
		return nil, fmt.Errorf("unknown SOCKS address")
	}
	if _, e = io.CopyN(io.Discard, c, int64(length+2)); e != nil {
		return nil, e
	}
	_ = c.SetDeadline(time.Time{})
	ok = true
	return c, nil
}
