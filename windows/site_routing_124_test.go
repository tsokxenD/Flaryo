package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSite124SearchDefaultMigrationAndAPI(t *testing.T) {
	old := `{"schema":2,"region":"auto","rules":[{"host":"keep.example","subdomains":true}],"directApps":[]}`
	a := &application{router: newRelay(), data: t.TempDir(), origin: "http://127.0.0.1:8364", prefix: "/local/"}
	if e := os.WriteFile(filepath.Join(a.data, "settings.json"), []byte(old), 0600); e != nil {
		t.Fatal(e)
	}
	cfg, e := loadSettings(a.data)
	if e != nil {
		t.Fatal(e)
	}
	a.cfg = cfg
	if !a.isDirect("www.google.com") || !a.isDirect("ya.ru") || !a.isDirect("test.keep.example") {
		t.Fatal("old config migration")
	}
	for _, h := range []string{"youtube.com", "maps.google.com", "accounts.google.com", "mail.yandex.ru", "example.com", "foo.google.com", "www.google.com.lookalike.test", "notgoogle.com"} {
		if a.isDirect(h) {
			t.Fatalf("overbroad default: %s", h)
		}
	}
	if _, e := a.toggleSite("www.google.com"); e == nil {
		t.Fatal("overlay pretended the active preset was removed")
	}
	for _, enable := range []bool{false, true} {
		q := httptest.NewRequest("POST", a.origin+a.prefix+"api/action", strings.NewReader(fmt.Sprintf(`{"op":"searchDirect","enabled":%t}`, enable)))
		q.Header.Set("Origin", a.origin)
		q.Header.Set("X-Emberlane-Request", "1")
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.serve(w, q)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
		c, e := loadSettings(a.data)
		if e != nil || c.SearchDirectOff == enable || len(c.Rules) != 1 || !c.Rules[0].Subdomains {
			t.Fatal("persist", enable, c, e)
		}
		if a.isDirect("ya.ru") != enable || !a.isDirect("test.keep.example") {
			t.Fatal("current policy")
		}
		for _, h := range searchDirectHosts {
			if matchRule(a.router.exclusions, h) != enable {
				t.Fatal("relay mode for", h)
			}
		}
	}
}
func TestSite124NormalizeTypedURL(t *testing.T) {
	for in, want := range map[string]string{"http://ExaMPle.org:80/a?b=3": "example.org", "HTTPS://WWW.EXAMPLE.ORG.:443/path": "www.example.org", "example.org/path": "example.org", "xn--e1afmkfd.xn--p1ai": "xn--e1afmkfd.xn--p1ai"} {
		got, e := normalizeRule(in)
		if e != nil || got != want {
			t.Fatal(in, got, e)
		}
	}
	mapped, e := canonicalSiteInput("https://пример.рф/поиск", func(s string) string {
		if s == "пример.рф" {
			return "xn--e1afmkfd.xn--p1ai"
		}
		return ""
	})
	if e != nil || mapped != "xn--e1afmkfd.xn--p1ai" {
		t.Fatal("typed IDN not canonicalized")
	}
	for _, in := range []string{"https://user@example.org/", "http://example.org:443/", "https://example.org:8443/x", "ftp://example.org/a", "https://localhost", "https://example.org:/"} {
		if _, e := normalizeRule(in); e == nil {
			t.Fatal("accepted", in)
		}
	}
}
func TestSite124TLSRedirectScopeAndReapply(t *testing.T) {
	var a, b atomic.Int32
	serve := func(tag string, count *atomic.Int32) http.HandlerFunc {
		return func(w http.ResponseWriter, q *http.Request) {
			count.Add(1)
			if q.URL.Path == "/out" {
				http.Redirect(w, q, "https://mail.yandex.ru/next", http.StatusFound)
				return
			}
			fmt.Fprint(w, tag+":"+q.Host)
		}
	}
	direct := httptest.NewTLSServer(serve("direct", &a))
	defer direct.Close()
	via := httptest.NewTLSServer(serve("proxy", &b))
	defer via.Close()
	r := newRelay()
	defer r.shutdown()
	r.setPort(9100)
	c := configDefaults()
	r.setExclusions(c.directSites(), nil)
	dial := func(ctx context.Context, server *httptest.Server) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", server.Listener.Addr().String())
	}
	r.dialDirect = func(ctx context.Context, addr string) (net.Conn, error) { return dial(ctx, direct) }
	r.dialTor = func(ctx context.Context, _ int, addr string) (net.Conn, error) { return dial(ctx, via) }
	px := httptest.NewServer(r.windowsProxy())
	defer px.Close()
	u, _ := url.Parse(px.URL)
	// Both httptest fixtures use Go's same local certificate for example.com.
	roots := x509.NewCertPool()
	roots.AddCert(direct.Certificate())
	roots.AddCert(via.Certificate())
	tr := &http.Transport{Proxy: http.ProxyURL(u), TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "example.com", MinVersion: tls.VersionTLS12}}
	cl := http.Client{Transport: tr, Timeout: 3 * time.Second}
	defer tr.CloseIdleConnections()
	get := func(path, want string) {
		t.Helper()
		res, e := cl.Get("https://" + path)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		body, e := io.ReadAll(res.Body)
		if e != nil || string(body) != want {
			t.Fatal(path, string(body), want, e)
		}
	}
	get("www.google.com/", "direct:www.google.com")
	get("yandex.ru/out", "proxy:mail.yandex.ru")
	get("google.com.other.test/", "proxy:google.com.other.test")
	c.SearchDirectOff = true
	r.setExclusions(c.directSites(), nil)
	get("www.google.com/", "proxy:www.google.com")
	c.Rules = []Rule{{Host: "yandex.ru", Subdomains: false}}
	r.setExclusions(c.directSites(), nil)
	get("yandex.ru/", "direct:yandex.ru")
	get("www.yandex.ru/", "proxy:www.yandex.ru")
	if a.Load() != 3 || b.Load() != 4 {
		t.Fatal("independent actual upstream counts", a.Load(), b.Load())
	}
}
func TestSite124EditsDuringDial(t *testing.T) {
	for _, changed := range []bool{false, true} {
		func() {
			connected := make(chan struct{})
			release := make(chan struct{})
			done := make(chan struct{})
			defer close(done)
			target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, "upstream proxied") }))
			defer target.Close()
			r := newRelay()
			defer r.shutdown()
			r.setPort(9100)
			r.dialTor = func(ctx context.Context, _ int, addr string) (net.Conn, error) {
				c, e := (&net.Dialer{}).DialContext(ctx, "tcp", target.Listener.Addr().String())
				close(connected)
				select {
				case <-release:
				case <-done:
				}
				return c, e
			}
			px := httptest.NewServer(r.windowsProxy())
			defer px.Close()
			u, _ := url.Parse(px.URL)
			tr := &http.Transport{Proxy: http.ProxyURL(u)}
			defer tr.CloseIdleConnections()
			cl := &http.Client{Transport: tr, Timeout: 3 * time.Second}
			code := make(chan int, 1)
			go func() {
				res, e := cl.Get("http://one.example/")
				if e != nil {
					code <- 0
					return
				}
				io.Copy(io.Discard, res.Body)
				res.Body.Close()
				code <- res.StatusCode
			}()
			select {
			case <-connected:
			case <-time.After(time.Second):
				t.Fatal("dial didn't start")
			}
			host := "other.example"
			if changed {
				host = "one.example"
			}
			r.setExclusions([]Rule{{Host: host}}, nil)
			close(release)
			got := <-code
			if (!changed && got != 200) || (changed && got != 503) {
				t.Fatal(changed, got)
			}
		}()
	}
}
func TestSite124OpenDownloadsAndUpload(t *testing.T) {
	// Stream from independent local upstream, with enough body to flush through the real HTTP proxy.
	type traffic struct{ start, cancel, finish chan struct{} }
	byPath := map[string]*traffic{}
	for _, k := range []string{"/affected", "/other", "/post"} {
		byPath[k] = &traffic{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	}
	for _, f := range byPath {
		defer func(f *traffic) {
			select {
			case <-f.finish:
			default:
				close(f.finish)
			}
		}(f)
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		f := byPath[q.URL.Path]
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(200)
		io.WriteString(w, strings.Repeat("x", 16384))
		w.(http.Flusher).Flush()
		close(f.start)
		select {
		case <-f.finish:
			io.WriteString(w, "tail")
		case <-q.Context().Done():
			close(f.cancel)
		}
	}))
	defer target.Close()
	r := newRelay()
	defer r.shutdown()
	r.setPort(9354)
	r.dialTor = func(ctx context.Context, _ int, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", target.Listener.Addr().String())
	}
	px := httptest.NewServer(r.windowsProxy())
	defer px.Close()
	u, _ := url.Parse(px.URL)
	tr := &http.Transport{Proxy: http.ProxyURL(u)}
	defer tr.CloseIdleConnections()
	cl := &http.Client{Transport: tr, Timeout: 4 * time.Second}
	type res struct {
		path string
		e    error
		body string
	}
	out := make(chan res, 3)
	committed := make(chan struct{})
	for path := range byPath {
		go func(path string) {
			host := "affected.test"
			if path == "/other" {
				host = "other.test"
			}
			method := "GET"
			if path == "/post" {
				method = "POST"
			}
			q, _ := http.NewRequest(method, "http://"+host+path, nil)
			resp, e := cl.Do(q)
			if e != nil {
				out <- res{path, e, ""}
				return
			}
			defer resp.Body.Close()
			var prefix string
			if path == "/affected" {
				if resp.StatusCode != 200 {
					out <- res{path, fmt.Errorf("unexpected pre-edit status: %d", resp.StatusCode), ""}
					return
				}
				var first [1]byte
				if _, e = io.ReadFull(resp.Body, first[:]); e != nil {
					out <- res{path, e, ""}
					return
				}
				prefix = string(first[:])
				close(committed)
			}
			b, e := io.ReadAll(resp.Body)
			out <- res{path, e, prefix + string(b)}
		}(path)
	}
	for _, f := range byPath {
		select {
		case <-f.start:
		case <-time.After(2 * time.Second):
			t.Fatal("upstream didn't start")
		}
	}
	// Upstream flush is not a downstream commit barrier. Before the client sees
	// any bytes a normal 503 is a valid complete response to a route switch.
	// This test is specifically for an already-started 200 transfer.
	select {
	case <-committed:
	case <-time.After(2 * time.Second):
		t.Fatal("client never received the first body byte")
	}
	r.setExclusions([]Rule{{Host: "affected.test"}}, nil)
	select {
	case <-byPath["/affected"].cancel:
	case <-time.After(time.Second):
		t.Fatal("obsolete download not canceled")
	}
	for _, p := range []string{"/other", "/post"} {
		select {
		case <-byPath[p].cancel:
			t.Fatal("interrupted unrelated download/committed upload", p)
		default:
		}
		close(byPath[p].finish)
	}
	for i := 0; i < 3; i++ {
		r := <-out
		if r.path == "/affected" {
			if r.e == nil {
				t.Fatal("truncated download framed as complete")
			}
		} else if r.e != nil || !strings.HasSuffix(r.body, "tail") {
			t.Fatal("unrelated/mutating request did not finish", r.path, r.e)
		}
	}
}
