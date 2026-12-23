package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const fixtureBridge = "webtunnel 192.0.2.99:443 0123456789ABCDEF0123456789ABCDEF01234567 url=https://bridge.example.test/authorized ver=0.0.1"

func TestBridgeAndScope(t *testing.T) {
	for _, name := range []string{"RULE.Example.org.", "site.example.org", "xn--e1afmkfd.xn--p1ai"} {
		if _, e := hostName(name); e != nil {
			t.Fatal(e)
		}
	}
	for _, name := range []string{"127.0.0.1", "a.local", "other.example.org/path", "foo", "a.\ninvalid"} {
		if _, e := hostName(name); e == nil {
			t.Fatal(name)
		}
	}
	for _, ip := range []string{"127.0.0.1", "::1", "10.0.0.2", "169.254.169.254", "100.64.0.1", "fc00::12", "64:ff9b::7f00:1"} {
		if publicIP(netip.MustParseAddr(ip)) {
			t.Fatal(ip)
		}
	}
	if !matchRule([]Rule{{"example.org", true}}, "login.example.org") || matchRule([]Rule{{"example.org", false}}, "login.example.org") || matchRule([]Rule{{"example.org", true}}, "badexample.org") {
		t.Fatal("rule boundaries inconsistent")
	}
	for _, s := range []string{fixtureBridge + "\nUseBridges 0", "obfs4 192.0.2.99:443 0123456789ABCDEF0123456789ABCDEF01234567 url=https://test.example", strings.Replace(fixtureBridge, "https:", "http:", 1)} {
		if _, e := bridgeLine(s); e == nil {
			t.Fatal("accepted invalid bridge")
		}
	}
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/settings" {
			t.Errorf("wrong Moat request: %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprintf(w, `{"settings":[{"bridge":{"type":"webtunnel","bridge_strings":[%q]}}]}`, fixtureBridge)
	}))
	defer ok.Close()
	bridges, e := retrieveBridges(context.Background(), ok.Client(), ok.URL+"/")
	if e != nil || len(bridges) != 1 || bridges[0] != fixtureBridge {
		t.Fatalf("official shape rejected: %v", e)
	}
	var requests atomic.Int32
	stopped := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(429) }))
	defer stopped.Close()
	if _, e = retrieveBridges(context.Background(), stopped.Client(), stopped.URL+"/"); e == nil || requests.Load() != 1 {
		t.Fatal("rate limit retried")
	}
}
func connectFixture(t *testing.T, endpoint, host string) (net.Conn, *bufio.Reader, int) {
	t.Helper()
	c, e := net.DialTimeout("tcp", endpoint, 2*time.Second)
	if e != nil {
		t.Fatal(e)
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(c, "CONNECT %s:443 HTTP/1.1\r\nHost: %s:443\r\n\r\n", host, host)
	r := bufio.NewReader(c)
	resp, e := http.ReadResponse(r, &http.Request{Method: "CONNECT"})
	if e != nil {
		c.Close()
		t.Fatal(e)
	}
	return c, r, resp.StatusCode
}
func proxyFixture(t *testing.T, r *relay, all bool) string {
	t.Helper()
	l, e := loopback()
	if e != nil {
		t.Fatal(e)
	}
	s := server(r.handler(all))
	listenerServer(l, s)
	t.Cleanup(func() { s.Close() })
	return l.Addr().String()
}
func TestActualTCPBindingsFailClosed(t *testing.T) {
	r := newRelay()
	defer r.shutdown()
	r.setRules([]Rule{{"selected.example", false}})
	var direct, tor atomic.Int32
	echo := func() net.Conn { a, b := net.Pipe(); go func() { defer b.Close(); io.Copy(b, b) }(); return a }
	r.dialDirect = func(_ context.Context, addr string) (net.Conn, error) {
		direct.Add(1)
		if addr != "direct.example:443" {
			t.Errorf("UNEXPECTED DIRECT %s", addr)
			return nil, errors.New("wrong host")
		}
		return echo(), nil
	}
	r.dialTor = func(_ context.Context, p int, addr string) (net.Conn, error) {
		tor.Add(1)
		if p != 19050 || addr != "selected.example:443" {
			t.Errorf("wrong Tor target %s %d", addr, p)
			return nil, errors.New("wrong route")
		}
		return echo(), nil
	}
	listed := proxyFixture(t, r, false)
	strict := proxyFixture(t, r, true)
	c, _, status := connectFixture(t, listed, "selected.example")
	c.Close()
	if status != 503 || direct.Load() != 0 || tor.Load() != 0 {
		t.Fatal(status)
	}
	c, _, status = connectFixture(t, strict, "direct.example")
	c.Close()
	if status != 503 || direct.Load() != 0 {
		t.Fatal("strict window opened directly", status)
	}
	c, br, status := connectFixture(t, listed, "direct.example")
	if status != 200 || direct.Load() != 1 {
		t.Fatal("ordinary direct failed", status)
	}
	c.Write([]byte("direct"))
	x := make([]byte, 6)
	io.ReadFull(br, x)
	if string(x) != "direct" {
		t.Fatal("direct pipe failed", string(x))
	}
	r.setPort(19050)
	p, pr, status := connectFixture(t, listed, "selected.example")
	if status != 200 || tor.Load() != 1 || direct.Load() != 1 {
		t.Fatal("selected forwarded incorrectly", status)
	}
	p.Write([]byte("tor"))
	x = make([]byte, 3)
	io.ReadFull(pr, x)
	if string(x) != "tor" {
		t.Fatal("tor pipe failed")
	}
	r.setPort(0)
	if _, e := pr.ReadByte(); e == nil {
		t.Fatal("Tor stream not interrupted")
	}
	p.Close()
	c.Write([]byte("still"))
	x = make([]byte, 5)
	io.ReadFull(br, x)
	if string(x) != "still" {
		t.Fatal("unlisted direct stream interrupted by Tor loss")
	}
	r.setRules([]Rule{{"direct.example", false}})
	if _, e := br.ReadByte(); e == nil {
		t.Fatal("existing window kept old direct path after rule change")
	}
	c.Close()
	c, _, status = connectFixture(t, listed, "direct.example")
	c.Close()
	if status != 503 || direct.Load() != 1 {
		t.Fatal("newly protected host used direct", status, direct.Load())
	}
}
func TestViaSOCKSUsesRemoteDNS(t *testing.T) {
	l, e := loopback()
	if e != nil {
		t.Fatal(e)
	}
	defer l.Close()
	finished := make(chan string, 1)
	go func() {
		c, e := l.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		c.SetDeadline(time.Now().Add(2 * time.Second))
		init := make([]byte, 3)
		io.ReadFull(c, init)
		c.Write([]byte{5, 0})
		b := make([]byte, 5)
		io.ReadFull(c, b)
		host := make([]byte, int(b[4]))
		io.ReadFull(c, host)
		port := make([]byte, 2)
		io.ReadFull(c, port)
		if b[3] != 3 || binary.BigEndian.Uint16(port) != 443 {
			finished <- "wrong address type"
			return
		}
		c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0})
		finished <- string(host)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c, e := viaSOCKS(ctx, l.Addr().(*net.TCPAddr).Port, "selected.example:443")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	if got := <-finished; got != "selected.example" {
		t.Fatal(got)
	}
}
func TestControlReadinessAndWire(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	t.Cleanup(func() { b.Close() })
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		rd := bufio.NewReader(a)
		_, _ = rd.ReadString('\n')
		_, _ = io.WriteString(a, "250-status/bootstrap-phase=NOTICE BOOTSTRAP PROGRESS=100 TAG=done\r\n250-status/circuit-established=1\r\n250-net/listeners/socks=\"127.0.0.1:19050\"\r\n250 OK\r\n")
	}()
	// Use the opposite end for command and reader: fixture stays entirely in process.
	c := &torControl{b, bufio.NewReader(b)}
	progress, port, e := c.state()
	wg.Wait()
	if e != nil || progress != 100 || port != 19050 {
		t.Fatal(progress, port, e)
	}
}
func TestGeneratedTorConfigOnlyWebTunnel(t *testing.T) {
	d := t.TempDir()
	dir := filepath.Join(d, "tor")
	pt := filepath.Join(dir, "pluggable_transports")
	os.MkdirAll(pt, 0700)
	exe := filepath.Join(dir, "tor"+exeSuffix())
	os.WriteFile(exe, []byte("fixture"), 0700)
	os.WriteFile(filepath.Join(pt, "lyrebird"+exeSuffix()), []byte("fixture"), 0700)
	path, _, _, e := makeTorConfig(d, exe, "de", []string{fixtureBridge, "snowflake 192.0.2.1:443"})
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(path.file)
	if e != nil {
		t.Fatal(e)
	}
	s := string(b)
	for _, token := range []string{"UseBridges 1", "ClientTransportPlugin webtunnel exec", "CookieAuthentication 1", "ExitNodes {de}", "Bridge webtunnel"} {
		if !strings.Contains(s, token) {
			t.Fatal(token)
		}
	}
	if strings.Contains(s, "snowflake") {
		t.Fatal("different transport configured")
	}
}
