package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Session-only aggregate telemetry. No URLs, process paths, or IPs are retained.
type routeCounters struct {
	directApp, directSite, directErrors, proxyRequests, discordMedia atomic.Uint64
}
type routeSummary struct {
	Apps         uint64 `json:"apps"`
	Sites        uint64 `json:"sites"`
	Errors       uint64 `json:"errors"`
	Proxy        uint64 `json:"proxy"`
	DiscordMedia uint64 `json:"discordMedia"`
}

func (r *relay) routeSummary() routeSummary {
	return routeSummary{r.traffic.directApp.Load(), r.traffic.directSite.Load(), r.traffic.directErrors.Load(), r.traffic.proxyRequests.Load(), r.traffic.discordMedia.Load()}
}

var errWebRouteChanged = errors.New("route changed")

type routeReason uint8

const (
	routeDefault routeReason = iota
	routeSite
	routeApp
)

func (r *relay) observe(reason routeReason) {
	switch reason {
	case routeSite:
		r.traffic.directSite.Add(1)
	case routeApp:
		r.traffic.directApp.Add(1)
	default:
		r.traffic.proxyRequests.Add(1)
	}
}

func (r *relay) setExclusions(sites []Rule, apps []string) {
	r.mu.Lock()
	if slices.Equal(r.exclusions, sites) && slices.Equal(r.directApps, apps) {
		r.mu.Unlock()
		return
	}
	oldSites := r.exclusions
	appsChanged := !slices.Equal(r.directApps, apps)
	r.exclusions = append([]Rule(nil), sites...)
	r.directApps = append([]string(nil), apps...)
	currentSites, currentApps := r.exclusions, r.directApps
	r.generation++
	revision := r.generation
	candidates := make([]*connection, 0, len(r.streams))
	for c := range r.streams {
		if c.system && (appsChanged || matchRule(oldSites, c.host) != matchRule(currentSites, c.host)) {
			candidates = append(candidates, c)
		}
	}
	r.mu.Unlock()
	// A single settings edit may reconnect affected proxy-owned tunnels.
	// Reclassify on the original peer tuple before closing, without restarting the
	// engine or touching unrelated sockets. Don't hold the relay mutex across Windows APIs.
	for _, c := range candidates {
		var direct bool
		remote, local := c.peerTuple()
		if c.media {
			direct = r.discordMediaAllowed(remote, local, currentApps)
		} else {
			direct = r.excluded(c.host, remote, local, currentSites, currentApps)
		}
		if c.tor == !direct {
			continue
		}
		r.mu.Lock()
		_, present := r.streams[c]
		if r.generation != revision {
			// A concurrent Tor port update increments generation but does not change policy.
			// Only a newer policy invalidates this decision.
			present = present && slices.Equal(r.exclusions, currentSites) && slices.Equal(r.directApps, currentApps)
		}
		if present {
			delete(r.streams, c)
		}
		r.mu.Unlock()
		if present {
			c.stop()
		}
	}
}
func (r *relay) excluded(h string, remote, local net.Addr, sites []Rule, apps []string) bool {
	if matchRule(sites, h) {
		return true
	}
	if remote == nil || local == nil || len(apps) == 0 {
		return false
	}
	fn := r.resolveApp
	if fn == nil {
		fn = applicationDirect
	}
	return fn(remote.String(), local.String(), apps)
}
func (r *relay) chooseRoute(q *http.Request, h string) (int, uint64, routeReason) {
	r.mu.Lock()
	port, generation, sites, apps := r.port, r.generation, r.exclusions, r.directApps
	r.mu.Unlock()
	local, _ := q.Context().Value(http.LocalAddrContextKey).(net.Addr)
	remote, err := netip.ParseAddrPort(q.RemoteAddr)
	var peer net.Addr
	if err == nil {
		peer = net.TCPAddrFromAddrPort(remote)
	}
	if matchRule(sites, h) {
		return port, generation, routeSite
	}
	if r.excluded(h, peer, local, nil, apps) {
		return port, generation, routeApp
	}
	return port, generation, routeDefault
}
func (r *relay) discordMediaAllowed(remote, local net.Addr, apps []string) bool {
	if remote == nil || local == nil || len(apps) == 0 {
		return false
	}
	fn := r.resolveDiscordMedia
	if fn == nil {
		fn = discordApplicationDirect
	}
	return fn(remote.String(), local.String(), apps)
}
func (r *relay) chooseDiscordMedia(q *http.Request) (int, uint64, bool) {
	r.mu.Lock()
	port, gen, apps := r.port, r.generation, r.directApps
	r.mu.Unlock()
	local, _ := q.Context().Value(http.LocalAddrContextKey).(net.Addr)
	peer, e := netip.ParseAddrPort(q.RemoteAddr)
	if e != nil {
		return port, gen, false
	}
	return port, gen, r.discordMediaAllowed(net.TCPAddrFromAddrPort(peer), local, apps)
}

// Verify a completed dial against the current scoped policy. A concurrent edit
// to an unrelated site or an unrelated application is not a reason to reject
// a good connection. On success the caller owns r.mu until registration.
func (r *relay) lockCurrentWebRoute(q *http.Request, h string, port int, gen uint64, tor, media bool) bool {
	for attempt := 0; attempt < 4; attempt++ {
		r.mu.Lock()
		if r.generation == gen {
			return true
		}
		r.mu.Unlock()
		if media {
			_, g, ok := r.chooseDiscordMedia(q)
			if !ok {
				return false
			}
			gen = g
			continue
		}
		curr, g, reason := r.chooseRoute(q, h)
		if tor != (reason == routeDefault) || (tor && curr != port) {
			return false
		}
		gen = g
	}
	return false
}
func (r *relay) dialRoute(ctx context.Context, port int, tor bool, h, p string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	addr := net.JoinHostPort(h, p)
	if tor {
		return r.dialTor(ctx, port, addr)
	}
	return r.dialDirect(ctx, addr)
}
func (r *relay) windowsProxy() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		connect := q.Method == http.MethodConnect
		if q.URL == nil || q.URL.User != nil || q.URL.Fragment != "" || q.URL.Opaque != "" || q.URL.Host == "" {
			http.Error(w, "Expected an HTTP proxy request.", 400)
			return
		}
		if connect && (q.URL.Path != "" || q.URL.RawQuery != "" || q.URL.Scheme != "") {
			http.Error(w, "Invalid HTTPS tunnel.", 400)
			return
		}
		if !connect && q.URL.Scheme != "http" {
			http.Error(w, "Expected a public HTTP site or HTTPS tunnel.", 400)
			return
		}
		h, e := proxyTargetHost(q.URL.Hostname())
		p := q.URL.Port()
		// RFC 8656 TURN TCP ports are admitted only for an explicitly
		// exempt local Discord process; the default proxy policy stays 443.
		mediaPort, _ := strconv.Atoi(p)
		media := connect && (p == "80" || p == "3478" || p == "5349" || (mediaPort >= 50000 && mediaPort <= 65535))
		if e != nil || strings.Contains(q.URL.Host, "%") ||
			(connect && p != "443" && !media) || (!connect && p != "" && p != "80") {
			http.Error(w, "Public address on standard web port required.", 403)
			return
		}
		if !connect {
			p = "80"
		}
		select {
		case r.limit <- struct{}{}:
			defer func() { <-r.limit }()
		default:
			http.Error(w, "Too many proxy connections.", 429)
			return
		}
		var port int
		var gen uint64
		var reason routeReason
		if media {
			var permitted bool
			port, gen, permitted = r.chooseDiscordMedia(q)
			if !permitted {
				http.Error(w, "Media tunnel requires a direct Discord rule.", 403)
				return
			}
			reason = routeApp
		} else {
			port, gen, reason = r.chooseRoute(q, h)
		}
		r.observe(reason)
		toTor := reason == routeDefault
		if toTor && port == 0 {
			http.Error(w, "The proxy is offline. Direct fallback is off.", 503)
			return
		}
		if !connect {
			r.forwardHTTP(w, q, h, port, gen, toTor)
			return
		}
		peer, e := r.dialRoute(q.Context(), port, toTor, h, p)
		if e != nil {
			if !toTor {
				r.traffic.directErrors.Add(1)
			}
			http.Error(w, "Selected HTTPS route unavailable.", 502)
			return
		}
		defer peer.Close()
		if !r.lockCurrentWebRoute(q, h, port, gen, toTor, media) {
			http.Error(w, "Route changed; retry.", 503)
			return
		}
		hijack, ok := w.(http.Hijacker)
		if !ok {
			r.mu.Unlock()
			http.Error(w, "Proxy handshake unavailable.", 500)
			return
		}
		client, rw, e := hijack.Hijack()
		if e != nil {
			r.mu.Unlock()
			return
		}
		c := &connection{browser: client, target: peer, tor: toTor, host: h, system: true, media: media}
		r.streams[c] = struct{}{}
		r.mu.Unlock()
		defer func() { client.Close(); r.mu.Lock(); delete(r.streams, c); r.mu.Unlock() }()
		_ = client.SetDeadline(time.Time{})
		if media {
			r.traffic.discordMedia.Add(1)
		}
		if _, e = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); e != nil {
			return
		}
		if rw.Flush() != nil {
			return
		}
		done := make(chan struct{})
		go func() { _, _ = io.Copy(client, peer); client.Close(); peer.Close(); close(done) }()
		_, _ = io.Copy(peer, rw.Reader)
		peer.Close()
		client.Close()
		<-done
	})
}
func dropHopHeaders(h http.Header) {
	for _, raw := range h.Values("Connection") {
		for _, v := range strings.Split(raw, ",") {
			h.Del(strings.TrimSpace(v))
		}
	}
	for _, key := range []string{"Connection", "Proxy-Connection", "Proxy-Authenticate", "Proxy-Authorization", "Keep-Alive", "Te", "Trailer", "Transfer-Encoding", "Upgrade"} {
		h.Del(key)
	}
}
func (r *relay) forwardHTTP(w http.ResponseWriter, q *http.Request, h string, port int, gen uint64, tor bool) {
	if q.Header.Get("Upgrade") != "" {
		http.Error(w, "Use a secure HTTPS connection (wss).", 400)
		return
	}
	ctx, cancel := context.WithCancel(q.Context())
	defer cancel()
	v := q.Clone(ctx)
	u := *v.URL
	u.Host = h
	if strings.Contains(h, ":") {
		u.Host = "[" + h + "]"
	}
	v.URL = &u
	v.Host = u.Host
	v.RequestURI = ""
	dropHopHeaders(v.Header)
	v.Header.Del("X-Forwarded-For")
	v.Header.Del("Forwarded")
	v.Header.Del("Via")
	// Never borrow the caller's environment proxy, auto-follow redirects, or dial
	// the text from an arbitrary Host header.
	local, _ := q.Context().Value(http.LocalAddrContextKey).(net.Addr)
	parsed, e := netip.ParseAddrPort(q.RemoteAddr)
	var remote net.Addr
	if e == nil {
		remote = net.TCPAddrFromAddrPort(parsed)
	}
	c := &connection{httpCancel: cancel, httpPeer: remote, httpLocal: local, system: true, host: h, tor: tor}
	defer func() { r.mu.Lock(); delete(r.streams, c); r.mu.Unlock() }()
	t := &http.Transport{Proxy: nil, DisableKeepAlives: true, DisableCompression: true, ResponseHeaderTimeout: 18 * time.Second, MaxResponseHeaderBytes: 96 << 10,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if network != "tcp" || addr != net.JoinHostPort(h, "80") {
				return nil, errors.New("unexpected HTTP destination")
			}
			// net/http may detach DialContext from the request cancellation:
			// our context is the lifetime of this single request transport.
			peer, e := r.dialRoute(v.Context(), port, tor, h, "80")
			if e != nil {
				return nil, e
			}
			if !r.lockCurrentWebRoute(q, h, port, gen, tor, false) {
				peer.Close()
				return nil, errWebRouteChanged
			}
			if v.Context().Err() != nil {
				r.mu.Unlock()
				peer.Close()
				return nil, v.Context().Err()
			}
			// A live download is interrupted only when its effective route changes.
			// Do not interrupt/replay a POST or other mutation already in flight.
			if (q.Method == "GET" || q.Method == "HEAD") && q.ContentLength == 0 {
				r.streams[c] = struct{}{}
			}
			r.mu.Unlock()
			return peer, nil
		}}
	defer t.CloseIdleConnections()
	resp, e := t.RoundTrip(v)
	if e != nil {
		if errors.Is(e, errWebRouteChanged) || ctx.Err() != nil {
			http.Error(w, "Route changed; retry.", 503)
			return
		}
		if !tor {
			r.traffic.directErrors.Add(1)
		}
		http.Error(w, "Selected HTTP route unavailable.", 502)
		return
	}
	defer resp.Body.Close()
	dropHopHeaders(resp.Header)
	for k, values := range resp.Header {
		for _, value := range values {
			w.Header().Add(k, value)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if _, e = io.Copy(w, resp.Body); e != nil || v.Context().Err() != nil {
		// Headers/body may already be on the wire: do not frame a truncated page as a successful complete response.
		panic(http.ErrAbortHandler)
	}
}
