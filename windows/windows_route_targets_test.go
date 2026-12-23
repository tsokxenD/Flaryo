package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRoutePublicLiteralTargetsWithAppRules(t *testing.T) {
	r := newRelay()
	r.setPort(9050)
	r.resolveApp = func(remote, local string, s []string) bool {
		return len(s) == 1 && strings.HasSuffix(s[0], `\Example.exe`)
	}
	var selected []string
	var recorded sync.Mutex
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, q.Host) }))
	defer origin.Close()
	u, _ := url.Parse(origin.URL)
	dial := func(ctx context.Context, route, addr string) (net.Conn, error) {
		recorded.Lock()
		selected = append(selected, route+" "+addr)
		recorded.Unlock()
		return (&net.Dialer{}).DialContext(ctx, "tcp", u.Host)
	}
	r.dialDirect = func(ctx context.Context, addr string) (net.Conn, error) { return dial(ctx, "direct", addr) }
	r.dialTor = func(ctx context.Context, port int, addr string) (net.Conn, error) {
		if port != 9050 {
			return nil, fmt.Errorf("wrong SOCKS port")
		}
		return dial(ctx, "tor", addr)
	}
	s := httptest.NewServer(r.windowsProxy())
	defer s.Close()
	p, _ := url.Parse(s.URL)
	tr := &http.Transport{Proxy: http.ProxyURL(p)}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, Timeout: 2 * time.Second}
	request := func(addr, body string, status int) {
		t.Helper()
		res, e := c.Get("http://" + addr + "/")
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != status || body != "" && string(b) != body {
			t.Fatalf("%s: HTTP %d, %q, %v", addr, res.StatusCode, b, e)
		}
	}
	// Existing matching by host stays DNS-only. A selected proxy-aware app may
	// legitimately send public IPv4/IPv6 requests; the same target defaults to Tor.
	request("8.8.8.8", "8.8.8.8", 200)
	r.setExclusions(nil, []string{`C:\Apps\Example.exe`})
	request("[2606:4700:4700::1111]", "[2606:4700:4700::1111]", 200)
	request("127.0.0.1", "", 403)
	request("0x7f.1", "", 403)
	request("127.000.0.1", "", 403)
	request("[fec0::1234]", "", 403)
	request("8.8.8.8:8080", "", 403)
	want := []string{"tor 8.8.8.8:80", "direct [2606:4700:4700::1111]:80"}
	recorded.Lock()
	defer recorded.Unlock()
	if fmt.Sprint(selected) != fmt.Sprint(want) {
		t.Fatalf("route choices %v, want %v", selected, want)
	}
}

func TestPublicDialEndpointRestrictionsBeforeAnyConnection(t *testing.T) {
	for _, raw := range []string{"0.1.2.3", "::2", "fec0::1", "::ffff:127.0.0.1", "2002:7f00:1::", "100::1"} {
		if publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("nonpublic %s accepted", raw)
		}
	}
	for _, raw := range []string{"127.0.0.1:80", "[::1]:443", "[fe80::1%eth0]:443", "0x7f.1:80"} {
		if c, e := publicTCP(context.Background(), raw); e == nil {
			c.Close()
			t.Errorf("private target %s dialed", raw)
		}
	}
}

func TestSocksFramesKeepDomainsAndNumericFormsDistinct(t *testing.T) {
	domain := socksTargetFrame("example.org", 443)
	wantDomain := append([]byte{5, 1, 0, 3, 11}, []byte("example.org")...)
	wantDomain = append(wantDomain, 1, 187)
	if !bytes.Equal(domain, wantDomain) {
		t.Fatalf("domain resolution would no longer occur through SOCKS: %v", domain)
	}
	if got := socksTargetFrame("8.8.4.4", 80); !bytes.Equal(got, []byte{5, 1, 0, 1, 8, 8, 4, 4, 0, 80}) {
		t.Fatalf("invalid IPv4 SOCKS request: %v", got)
	}
	got := socksTargetFrame("2606:4700:4700::1111", 443)
	if len(got) != 22 || got[3] != 4 || got[4] != 0x26 || got[19] != 0x11 || got[20] != 1 || got[21] != 187 {
		t.Fatalf("invalid IPv6 SOCKS request: %v", got)
	}
}
