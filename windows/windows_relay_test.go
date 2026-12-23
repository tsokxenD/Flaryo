package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSplitProxyLiveRules(t *testing.T) {
	var directHits, torHits atomic.Int32
	direct := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { directHits.Add(1); fmt.Fprint(w, "DIRECT fixture") }))
	defer direct.Close()
	via := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { torHits.Add(1); fmt.Fprint(w, "TOR fixture") }))
	defer via.Close()
	dial := func(ctx context.Context, u string) (net.Conn, error) {
		v, _ := url.Parse(u)
		return (&net.Dialer{}).DialContext(ctx, "tcp", v.Host)
	}
	r := newRelay()
	defer r.shutdown()
	r.dialDirect = func(ctx context.Context, dst string) (net.Conn, error) { return dial(ctx, direct.URL) }
	r.dialTor = func(ctx context.Context, port int, dst string) (net.Conn, error) { return dial(ctx, via.URL) }
	s := httptest.NewServer(r.windowsProxy())
	defer s.Close()
	u, _ := url.Parse(s.URL)
	tr := &http.Transport{Proxy: http.ProxyURL(u), TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} // local ephemeral test certificates only
	c := &http.Client{Transport: tr, Timeout: 2 * time.Second}
	defer tr.CloseIdleConnections()
	get := func(host, want string) {
		t.Helper()
		resp, e := c.Get("https://" + host + "/")
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if string(body) != want {
			t.Fatalf("%s: got %s want %s", host, body, want)
		}
	}
	r.setPort(9000)
	get("sample.test", "TOR fixture")
	get("second.test", "TOR fixture")
	r.setExclusions([]Rule{{Host: "sample.test"}}, nil)
	get("sample.test", "DIRECT fixture")
	get("second.test", "TOR fixture")
	get("www.sample.test", "TOR fixture")
	r.setPort(0)
	get("sample.test", "DIRECT fixture")
	if resp, e := c.Get("https://second.test/"); e == nil {
		resp.Body.Close()
		t.Fatal("Tor off unexpectedly allowed request")
	}
	r.setPort(9000)
	r.setExclusions(nil, nil)
	get("sample.test", "TOR fixture")
	if directHits.Load() != 2 || torHits.Load() != 5 {
		t.Fatalf("unexpected route counts %v %v", directHits.Load(), torHits.Load())
	}
}
func TestWebRelayPlainHTTPAndAuthority(t *testing.T) {
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if q.Host != "exact.test" || q.Header.Get("Proxy-Authorization") != "" || q.Header.Get("X-Custom-Hop") != "" {
			http.Error(w, "wrong authority / hop headers", 500)
			return
		}
		fmt.Fprintf(w, "%s:%s", q.Method, q.URL.Query().Get("x"))
	}))
	defer h.Close()
	u, _ := url.Parse(h.URL)
	r := newRelay()
	defer r.shutdown()
	r.setExclusions([]Rule{{Host: "exact.test"}}, nil)
	r.dialDirect = func(ctx context.Context, dst string) (net.Conn, error) {
		if dst != "exact.test:80" {
			return nil, fmt.Errorf("unexpected destination %s", dst)
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", u.Host)
	}
	p := httptest.NewServer(r.windowsProxy())
	defer p.Close()
	pu, _ := url.Parse(p.URL)
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(pu)}, Timeout: 2 * time.Second}
	q, _ := http.NewRequest("POST", "http://exact.test/?x=1", strings.NewReader("sample"))
	q.Header.Set("Proxy-Authorization", "secret")
	q.Header.Set("Connection", "X-Custom-Hop")
	q.Header.Set("X-Custom-Hop", "secret")
	rs, e := c.Do(q)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := io.ReadAll(rs.Body)
	rs.Body.Close()
	if rs.StatusCode != 200 || string(b) != "POST:1" {
		t.Fatalf("status %v body %s", rs.StatusCode, b)
	}
	rs, e = http.Get(p.URL + "/no-forward")
	if e != nil {
		t.Fatal(e)
	}
	rs.Body.Close()
	if rs.StatusCode != 400 {
		t.Fatalf("Accepted origin form %d", rs.StatusCode)
	}
}

func TestAppRuleChangesOnlyMatchingExistingTunnels(t *testing.T) {
	exception := `C:\Users\Local\AppData\Local\Discord\app-1.0.9000\Discord.exe`
	checkCurrentAppTunnels(t, exception, func(bypass []string) bool { return len(bypass) == 1 && bypass[0] == exception })
}
func checkCurrentAppTunnels(t *testing.T, exception string, match func([]string) bool) {
	t.Helper()
	r := newRelay()
	defer r.shutdown()
	var mu sync.Mutex
	targetSource := ""
	r.resolveApp = func(remote, local string, bypass []string) bool {
		mu.Lock()
		defer mu.Unlock()
		return remote == targetSource && match(bypass)
	}
	// The test fake echoes one-byte requests with the selected route. The
	// production TLS tunnel remains opaque.
	echo := func(tag byte) net.Conn {
		a, b := net.Pipe()
		go func() {
			defer b.Close()
			buf := []byte{0}
			for {
				if _, e := io.ReadFull(b, buf); e != nil {
					return
				}
				if _, e := b.Write([]byte{tag}); e != nil {
					return
				}
			}
		}()
		return a
	}
	r.dialTor = func(context.Context, int, string) (net.Conn, error) { return echo('T'), nil }
	r.dialDirect = func(context.Context, string) (net.Conn, error) { return echo('D'), nil }
	r.setPort(9000)
	s := httptest.NewServer(r.windowsProxy())
	defer s.Close()
	u, _ := url.Parse(s.URL)
	open := func(target bool) (net.Conn, *bufio.Reader) {
		t.Helper()
		c, e := net.DialTimeout("tcp", u.Host, 1*time.Second)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		if target {
			mu.Lock()
			targetSource = c.LocalAddr().String()
			mu.Unlock()
		}
		_, e = io.WriteString(c, "CONNECT chat.example:443 HTTP/1.1\r\nHost: chat.example:443\r\n\r\n")
		if e != nil {
			t.Fatal(e)
		}
		b := bufio.NewReader(c)
		header, e := b.ReadString('\n')
		if e != nil || !strings.HasPrefix(header, "HTTP/1.1 200") {
			t.Fatalf("invalid CONNECT: %s %v", header, e)
		}
		for {
			line, e := b.ReadString('\n')
			if e != nil {
				t.Fatal(e)
			}
			if line == "\r\n" {
				break
			}
		}
		return c, b
	}
	route := func(c net.Conn, b *bufio.Reader, want byte) {
		t.Helper()
		if _, e := io.WriteString(c, "?"); e != nil {
			t.Fatal(e)
		}
		v, e := b.ReadByte()
		if e != nil || v != want {
			t.Fatalf("received %q %v, want %q", v, e, want)
		}
	}
	affected, a := open(true)
	unrelated, b := open(false)
	route(affected, a, 'T')
	route(unrelated, b, 'T')
	r.setExclusions(nil, []string{exception})
	if _, e := a.ReadByte(); !errors.Is(e, io.EOF) {
		t.Fatalf("old matching connection not closed, got %v", e)
	}
	route(unrelated, b, 'T')
	newTarget, fresh := open(true)
	route(newTarget, fresh, 'D')
	r.setExclusions(nil, nil)
	if _, e := fresh.ReadByte(); !errors.Is(e, io.EOF) {
		t.Fatalf("old direct connection not closed, got %v", e)
	}
	route(unrelated, b, 'T')
	summary := r.routeSummary()
	if summary.Apps != 1 || summary.Sites != 0 || summary.Proxy != 2 || summary.Errors != 0 {
		t.Fatalf("route summary mismatch: %+v", summary)
	}
}
