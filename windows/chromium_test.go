package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestChromiumRealHTTPS(t *testing.T) {
	chrome := os.Getenv("EMBER_CHROME")
	if chrome == "" {
		t.Skip("set EMBER_CHROME for actual Chromium integration")
	}
	var lead, other atomic.Int32
	origin := func(name string, hits *atomic.Int32) *httptest.Server {
		return httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			hits.Add(1)
			fmt.Fprintf(w, "<html><p>%s</p></html>", name)
		}))
	}
	direct := origin("direct-test-page", &lead)
	defer direct.Close()
	selected := origin("tor-test-page", &other)
	defer selected.Close()
	pin := func(h *httptest.Server) string {
		k := sha256.Sum256(h.Certificate().RawSubjectPublicKeyInfo)
		return base64.StdEncoding.EncodeToString(k[:])
	}
	r := newRelay()
	defer r.shutdown()
	r.setRules([]Rule{{"selected.example.test", false}})
	r.dialDirect = func(ctx context.Context, v string) (net.Conn, error) {
		if v != "direct.example.test:443" {
			return nil, fmt.Errorf("unexpected direct %s", v)
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", direct.Listener.Addr().String())
	}
	r.dialTor = func(ctx context.Context, p int, v string) (net.Conn, error) {
		if p != 19050 || v != "selected.example.test:443" {
			return nil, fmt.Errorf("unexpected Tor %s %d", v, p)
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", selected.Listener.Addr().String())
	}
	r.setPort(19050)
	listener, e := loopback()
	if e != nil {
		t.Fatal(e)
	}
	h := server(r.handler(false))
	listenerServer(listener, h)
	defer h.Close()
	proxy := listener.Addr().String()
	run := func(host string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		output, _ := exec.CommandContext(ctx, chrome, "--no-sandbox", "--disable-dev-shm-usage", "--headless", "--disable-background-networking", "--disable-quic",
			"--ignore-certificate-errors-spki-list="+pin(direct)+","+pin(selected),
			"--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1",
			"--user-data-dir="+t.TempDir(), "--proxy-server=http://"+proxy, "--proxy-bypass-list=<-loopback>", "--dump-dom", "https://"+host+"/").CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("chromium timeout %s", host)
		}
		return string(output)
	}
	if got := run("direct.example.test"); !strings.Contains(got, "direct-test-page") {
		t.Fatalf("direct route: %s", got)
	}
	if got := run("selected.example.test"); !strings.Contains(got, "tor-test-page") {
		t.Fatalf("proxy route: %s", got)
	}
	if lead.Load() < 1 || other.Load() < 1 {
		t.Fatal("fixture origins received no HTTPS")
	}
	beforeD, beforeT := lead.Load(), other.Load()
	r.setPort(0)
	if got := run("selected.example.test"); strings.Contains(got, "tor-test-page") || strings.Contains(got, "direct-test-page") {
		t.Fatal("blocked route reached an origin")
	}
	if lead.Load() != beforeD || other.Load() != beforeT {
		t.Fatal("blocked route reached an origin")
	}
	h.Close()
	if got := run("direct.example.test"); strings.Contains(got, "direct-test-page") {
		t.Fatal("mandatory local proxy was ignored")
	}
	if lead.Load() != beforeD || other.Load() != beforeT {
		t.Fatal("browser reached origin after proxy stopped")
	}
}
