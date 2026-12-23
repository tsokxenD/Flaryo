package main

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"strings"
	"time"
)

var errSiteIconUnavailable = errors.New("Значок сайта недоступен.")

func siteIconHost(raw string) (string, error) {
	raw = strings.TrimPrefix(strings.TrimSpace(raw), "*.")
	h, e := hostName(raw)
	if e != nil {
		return "", errSiteIconUnavailable
	}
	for _, suffix := range []string{".local", ".localhost", ".localdomain", ".internal", ".intranet", ".lan", ".corp", ".home", ".arpa", ".onion", ".i2p", ".test", ".invalid", ".example", ".alt"} {
		if strings.HasSuffix(h, suffix) {
			return "", errSiteIconUnavailable
		}
	}
	return h, nil
}
func iconPublicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return publicIP(ip) && ip != netip.MustParseAddr("168.63.129.16") && (ip.Is4() || netip.MustParsePrefix("2000::/3").Contains(ip))
}

type iconResolver func(context.Context, string, string) ([]netip.Addr, error)
type iconDialer func(context.Context, string, string) (net.Conn, error)

func pinnedIconDial(ctx context.Context, network, addr string, allowed func(string) bool, lookup iconResolver, dial iconDialer) (net.Conn, error) {
	host, port, e := net.SplitHostPort(addr)
	if e != nil || port != "443" || network != "tcp" {
		return nil, errSiteIconUnavailable
	}
	h, e := siteIconHost(host)
	if e != nil || !allowed(h) {
		return nil, errSiteIconUnavailable
	}
	ips, e := lookup(ctx, "ip", h+".")
	if e != nil || len(ips) == 0 || len(ips) > 64 {
		return nil, errSiteIconUnavailable
	}
	// Pin every connection to already vetted addresses, never pass a hostname
	// into the second dial. Mixed public/private answers are rejected outright.
	for _, ip := range ips {
		if !iconPublicIP(ip) {
			return nil, errSiteIconUnavailable
		}
	}
	for i, ip := range ips {
		if i >= 4 || ctx.Err() != nil || !allowed(h) {
			break
		}
		c, e := dial(ctx, "tcp", net.JoinHostPort(ip.Unmap().String(), "443"))
		if e == nil {
			return c, nil
		}
	}
	return nil, errSiteIconUnavailable
}

type siteIconFetch func(context.Context, string, func(string) bool) ([]byte, error)

func fetchSiteIcon(ctx context.Context, host string, allowed func(string) bool) ([]byte, error) {
	h, e := siteIconHost(host)
	if e != nil || h != host || !allowed(h) {
		return nil, errSiteIconUnavailable
	}
	dial := net.Dialer{Timeout: 1800 * time.Millisecond}
	tr := &http.Transport{Proxy: nil, DialContext: func(c context.Context, n, a string) (net.Conn, error) {
		return pinnedIconDial(c, n, a, allowed, net.DefaultResolver.LookupNetIP, dial.DialContext)
	}, DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 16384, TLSHandshakeTimeout: 3 * time.Second, ResponseHeaderTimeout: 3 * time.Second}
	defer tr.CloseIdleConnections()
	return discoverSiteIcon(ctx, h, allowed, tr)
}
func iconURL(u *url.URL, host string, allowed func(string) bool) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.Port() != "" && u.Port() != "443" || len(u.String()) > 1800 || strings.ContainsAny(u.Path, "\\\x00\n\r") {
		return false
	}
	dest, e := siteIconHost(u.Hostname())
	if e != nil || !iconOriginFamily(host, dest) {
		return false
	}
	return allowed(dest)
}

// Do not guess eTLD+1: strip only the conventional www label from the
// saved rule, then require a DNS-label boundary AND current direct permission.
func iconOriginFamily(host, dest string) bool {
	root := strings.TrimPrefix(host, "www.")
	return dest == host || dest == root || strings.HasSuffix(dest, "."+root)
}

func resolveIconRef(raw string, base *url.URL, host string, allowed func(string) bool) *url.URL {
	if raw == "" || len(raw) > 1600 || strings.ContainsAny(raw, "\\\x00\r\n") {
		return nil
	}
	p, e := url.Parse(raw)
	if e != nil {
		return nil
	}
	u := base.ResolveReference(p)
	u.Fragment = ""
	if !iconURL(u, host, allowed) {
		return nil
	}
	return u
}
func usableIconPath(u *url.URL) bool {
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".svg", ".html", ".js", ".xml":
		return false
	}
	return true
}

// Recognize only inert <base>/<link> in a bounded HTML head, not arbitrary
// markup or script. HTML pages often use unquoted paths, raw JS '<' and '&'.
func iconCandidates(page []byte, base *url.URL, host string, allowed func(string) bool) []*url.URL {
	icons, _ := iconHeadLinks(page, base, host, allowed)
	return icons
}
func iconHeadLinks(page []byte, base *url.URL, host string, allowed func(string) bool) ([]*url.URL, *url.URL) {
	text := string(page)
	lower := strings.ToLower(textASCII(text))
	// Keep one byte per original byte so the index in lower always matches text.
	var refs []string
	var manifest string
	root := base
	hasBase := false
	for pos, tags := 0, 0; pos < len(text) && tags < 5000; tags++ {
		n := strings.IndexByte(text[pos:], '<')
		if n < 0 {
			break
		}
		n += pos
		pos = n + 1
		if strings.HasPrefix(lower[n:], "<!--") {
			e := strings.Index(lower[pos+3:], "-->")
			if e < 0 {
				break
			}
			pos = pos + 3 + e + 3
			continue
		}
		k := pos
		closing := false
		if k < len(text) && text[k] == '/' {
			closing = true
			k++
		}
		start := k
		for k < len(text) && isIconTagChar(text[k]) {
			k++
		}
		if k == start {
			continue
		}
		name := lower[start:k]
		if name == "body" || closing && name == "head" {
			break
		}
		end := k
		var q byte
		for ; end < len(text); end++ {
			c := text[end]
			if q != 0 {
				if c == q {
					q = 0
				}
				continue
			}
			if c == '"' || c == 39 {
				q = c
			}
			if c == '>' {
				break
			}
		}
		if end == len(text) {
			break
		}
		pos = end + 1
		if closing {
			continue
		}
		if name == "script" || name == "style" || name == "title" || name == "textarea" || name == "noscript" || name == "template" {
			mark := "</" + name
			v := strings.Index(lower[pos:], mark)
			if v < 0 {
				break
			}
			pos += v
			continue
		}
		if name != "link" && name != "base" {
			continue
		}
		rel, href := "", ""
		for k < end {
			for k < end && (text[k] <= ' ' || text[k] == '/') {
				k++
			}
			b := k
			for k < end && text[k] > ' ' && text[k] != '=' && text[k] != '/' {
				k++
			}
			if b == k {
				k++
				continue
			}
			key := lower[b:k]
			for k < end && text[k] <= ' ' {
				k++
			}
			if k == end || text[k] != '=' {
				continue
			}
			k++
			for k < end && text[k] <= ' ' {
				k++
			}
			var value string
			if k < end && (text[k] == '"' || text[k] == 39) {
				q := text[k]
				k++
				b = k
				for k < end && text[k] != q {
					k++
				}
				value = text[b:k]
				if k < end {
					k++
				}
			} else {
				b = k
				for k < end && text[k] > ' ' {
					k++
				}
				value = text[b:k]
			}
			if key == "href" && href == "" {
				href = strings.TrimSpace(html.UnescapeString(value))
			}
			if key == "rel" && rel == "" {
				rel = strings.ToLower(value)
			}
		}
		if href == "" || len(href) > 1600 || strings.ContainsAny(href, "\\\r\n") {
			continue
		}
		if name == "base" {
			if !hasBase {
				hasBase = true
				if p, e := url.Parse(href); e == nil {
					// Use the declared base only for URL resolution. Every
					// resulting destination is checked separately before I/O.
					root = base.ResolveReference(p)
				}
			}
			continue
		}
		for _, r := range strings.Fields(rel) {
			if r == "manifest" && manifest == "" {
				manifest = href
			}
			if r == "icon" || r == "apple-touch-icon" || r == "apple-touch-icon-precomposed" {
				if len(refs) < 24 {
					refs = append(refs, href)
				}
				break
			}
		}
	}
	var out []*url.URL
	seen := map[string]bool{}
	for _, r := range refs {
		u := resolveIconRef(r, root, host, allowed)
		if u == nil || !usableIconPath(u) {
			continue
		}
		if !seen[u.String()] {
			seen[u.String()] = true
			out = append(out, u)
			if len(out) == 4 {
				break
			}
		}
	}
	return out, resolveIconRef(manifest, root, host, allowed)
}
func isIconTagChar(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == ':'
}
func textASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 128 {
			b[i] = '?'
		}
	}
	return string(b)
}
func discoverSiteIcon(ctx context.Context, host string, allowed func(string) bool, tr http.RoundTripper) ([]byte, error) {
	c := &http.Client{Transport: tr, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		r.Header.Del("Referer")
		if len(via) > 2 || !iconURL(r.URL, host, allowed) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	base := &url.URL{Scheme: "https", Host: host, Path: "/"}
	get := func(u *url.URL, kind string) ([]byte, *url.URL, error) {
		if !iconURL(u, host, allowed) {
			return nil, nil, errSiteIconUnavailable
		}
		req, e := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if e != nil {
			return nil, nil, e
		}
		accept := "image/png,image/x-icon,image/vnd.microsoft.icon,image/jpeg,image/gif"
		limit := int64(512 * 1024)
		if kind != "image" {
			accept = "text/html,application/xhtml+xml"
			limit = 96 * 1024
			if kind == "manifest" {
				accept = "application/manifest+json,application/json"
				limit = 32 * 1024
			}
		}
		req.Header.Set("Accept", accept)
		req.Header.Set("User-Agent", "Flaryo/1.0 (site icon)")
		res, e := c.Do(req)
		if e != nil {
			return nil, nil, errSiteIconUnavailable
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			return nil, nil, errSiteIconUnavailable
		}
		if kind != "head" && res.ContentLength > limit {
			return nil, nil, errSiteIconUnavailable
		}
		limitRead := limit + 1
		if kind == "head" {
			limitRead = limit
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, limitRead))
		if e != nil || len(b) == 0 || int64(len(b)) > limit {
			return nil, nil, errSiteIconUnavailable
		}
		if kind == "image" {
			png, e := normalizeSiteIcon(b)
			return png, res.Request.URL, e
		}
		return b, res.Request.URL, nil
	}
	// Bound missing-icon traffic. Visited request URLs are never retried within
	// a job. Use final URLs after permitted redirects to resolve relative paths.
	seen := map[string]bool{}
	try := func(u *url.URL) ([]byte, bool) {
		key := u.String()
		if seen[key] || ctx.Err() != nil {
			return nil, false
		}
		seen[key] = true
		b, _, e := get(u, "image")
		return b, e == nil
	}
	origin := *base
	origin.Path = "/favicon.ico"
	if b, ok := try(&origin); ok {
		return b, nil
	}
	fallback := base
	if page, actual, e := get(base, "head"); e == nil {
		fallback = actual
		links, manifest := iconHeadLinks(page, actual, host, allowed)
		n := 0
		for _, link := range links {
			if seen[link.String()] {
				continue
			}
			if b, ok := try(link); ok {
				return b, nil
			}
			n++
			if n >= 3 {
				break
			}
		}
		if manifest != nil && ctx.Err() == nil {
			if raw, mBase, e := get(manifest, "manifest"); e == nil {
				var m struct {
					Icons []struct {
						Src  string `json:"src"`
						Type string `json:"type"`
					} `json:"icons"`
				}
				if json.Unmarshal(raw, &m) == nil {
					n = 0
					for _, icon := range m.Icons[:min(len(m.Icons), 32)] {
						link := resolveIconRef(icon.Src, mBase, host, allowed)
						if link == nil || !usableIconPath(link) || strings.EqualFold(icon.Type, "image/svg+xml") || seen[link.String()] {
							continue
						}
						if b, ok := try(link); ok {
							return b, nil
						}
						n++
						if n >= 2 {
							break
						}
					}
				}
			}
		}
	}
	for _, p := range []string{"/favicon.ico", "/favicon.png", "/apple-touch-icon.png"} {
		if b, ok := try(fallback.ResolveReference(&url.URL{Path: p})); ok {
			return b, nil
		}
	}
	return nil, errSiteIconUnavailable
}
