package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegionScanLifecycleAndExpiry(t *testing.T) {
	var s regionScanner
	if v := s.snapshot(time.Now()); v.Running || len(v.Rows) != 4 || v.Rows["nl"].Status != "idle" {
		t.Fatal(v)
	}
	at := time.Now().Truncate(time.Millisecond)
	started := make(chan struct{})
	release := make(chan struct{})
	var calls atomic.Int32
	runner := func(ctx context.Context, report scanReport) error {
		calls.Add(1)
		report("de", scanRow{Status: "ok", MS: 132, At: at.UnixMilli()}, "Проверяем")
		close(started)
		<-ctx.Done()
		<-release
		report("nl", scanRow{Status: "ok", MS: 111}, "stale")
		return ctx.Err()
	}
	s.start(runner)
	<-started
	s.start(runner)
	if v := s.snapshot(at.Add(scanTTL - time.Millisecond)); !v.Running || v.Rows["de"].MS != 132 || v.Rows["nl"].Status != "queued" {
		t.Fatal(v)
	}
	if v := s.snapshot(at.Add(scanTTL)); v.Rows["de"].MS != 0 || v.Rows["de"].Status != "stale" {
		t.Fatal(v)
	}
	s.stop()
	s.start(runner)
	close(release)
	s.close()
	if v := s.snapshot(at); v.Running || v.Rows["nl"].MS != 0 || v.Rows["nl"].Status != "cancelled" || calls.Load() != 1 {
		t.Fatal(v)
	}
}

func TestRegionScanUnverifiedTLSReply(t *testing.T) {
	for _, body := range []string{`{"IsTor":false,"IP":"80.1.1.1"}`, `{"IsTor":true,"IP":"127.0.0.1"}`, `{"IsTor":true,"IP":"not-an-ip"}`, `{"IsTor":true}`, strings.Repeat("x", 2049)} {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
		_, e := readExitSample(context.Background(), srv.Client(), srv.URL)
		srv.Close()
		if e == nil {
			t.Error("unverified proof accepted")
		}
	}
}

func TestRegionScanEntryPointOffline(t *testing.T) {
	a := &application{cfg: configDefaults(), origin: "http://127.0.0.1:8192", prefix: "/token/", tor: newTor(t.TempDir(), "", newRelay())}
	for _, valid := range []bool{false, true} {
		r := httptest.NewRequest("POST", a.origin+a.prefix+"api/action", strings.NewReader(`{"op":"regionScan"}`))
		r.Header.Set("Content-Type", "application/json")
		if valid {
			r.Header.Set("Origin", a.origin)
			r.Header.Set("X-Emberlane-Request", "1")
		}
		w := httptest.NewRecorder()
		a.serve(w, r)
		if !valid && w.Code != 403 || valid && w.Code != 200 {
			t.Fatal(w.Code)
		}
	}
	end := time.Now().Add(time.Second)
	for a.regionScan.snapshot(time.Now()).Running && time.Now().Before(end) {
		time.Sleep(time.Millisecond)
	}
	v := a.regionScan.snapshot(time.Now())
	if v.Running || v.Rows["de"].Status != "error" || v.Rows["ca"].MS != 0 || a.desired.Load() || a.tor.inUse() {
		t.Fatal(v)
	}
}

// Subprocess control/SOCKS fixture. No public network: every HTTP request is
// relayed only to the loopback httptest TLS server. Tor never runs in this test.
func TestRegionDiagnosticChildFixture(t *testing.T) {
	if os.Getenv("EMBER_REGION_HELPER") != "1" {
		return
	}
	out := os.Stdout
	die := func(n int) { os.Exit(n) }
	raw, e := os.ReadFile(os.Args[len(os.Args)-1])
	if e != nil {
		die(3)
	}
	kv := map[string]string{}
	for _, l := range strings.Split(string(raw), "\n") {
		k, v, _ := strings.Cut(l, " ")
		if u, e := strconv.Unquote(v); e == nil {
			v = u
		}
		kv[k] = v
	}
	ctrl, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		die(4)
	}
	socks, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		die(5)
	}
	cookie := bytes.Repeat([]byte{3}, 32)
	if os.WriteFile(kv["CookieAuthFile"], cookie, 0600) != nil || os.WriteFile(kv["ControlPortWriteToFile"], []byte("PORT="+ctrl.Addr().String()), 0600) != nil {
		die(6)
	}
	upstream := os.Getenv("EMBER_REGION_UPSTREAM")
	if !strings.HasPrefix(upstream, "127.0.0.1:") {
		die(8)
	}
	var m sync.Mutex
	cc := ""
	used := map[string]bool{}
	go func() {
		for {
			c, e := socks.Accept()
			if e != nil {
				return
			}
			go func(d net.Conn) {
				defer d.Close()
				_ = d.SetDeadline(time.Now().Add(3 * time.Second))
				r := bufio.NewReader(d)
				b := make([]byte, 4)
				if _, e := io.ReadFull(r, b[:2]); e != nil || b[0] != 5 {
					return
				}
				methods := make([]byte, int(b[1]))
				_, _ = io.ReadFull(r, methods)
				if !bytes.Contains(methods, []byte{2}) {
					return
				}
				_, _ = d.Write([]byte{5, 2})
				if _, e := io.ReadFull(r, b[:2]); e != nil || b[0] != 1 {
					return
				}
				user := make([]byte, int(b[1]))
				_, _ = io.ReadFull(r, user)
				n, _ := r.ReadByte()
				pwd := make([]byte, int(n))
				_, _ = io.ReadFull(r, pwd)
				m.Lock()
				dupe := used[string(user)]
				used[string(user)] = true
				m.Unlock()
				if dupe || len(user) == 0 {
					return
				}
				_, _ = d.Write([]byte{1, 0})
				if _, e := io.ReadFull(r, b); e != nil || b[0] != 5 || b[3] != 3 {
					return
				}
				hn, _ := r.ReadByte()
				host := make([]byte, int(hn))
				_, _ = io.ReadFull(r, host)
				_, _ = io.ReadFull(r, b[:2])
				if string(host) != "example.com" {
					return
				}
				u, e := net.Dial("tcp", upstream)
				if e != nil {
					return
				}
				defer u.Close()
				_, _ = d.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 1})
				go io.Copy(u, r)
				_, _ = io.Copy(d, u)
			}(c)
		}
	}()
	for {
		c, e := ctrl.Accept()
		if e != nil {
			die(7)
		}
		go func(c net.Conn) {
			defer c.Close()
			r := bufio.NewScanner(c)
			if !r.Scan() || r.Text() != "AUTHENTICATE "+hex.EncodeToString(cookie) {
				return
			}
			fmt.Fprint(c, "250 OK\r\n")
			for r.Scan() {
				l := r.Text()
				switch {
				case strings.HasPrefix(l, "GETINFO status/bootstrap-phase"):
					fmt.Fprintf(c, "250-status/bootstrap-phase=NOTICE BOOTSTRAP PROGRESS=100 TAG=done\r\n250-status/circuit-established=1\r\n250 net/listeners/socks=%q\r\n", socks.Addr().String())
				case strings.HasPrefix(l, "SETCONF ExitNodes={"):
					m.Lock()
					cc = strings.TrimSuffix(strings.TrimPrefix(l, "SETCONF ExitNodes={"), "}")
					m.Unlock()
					fmt.Fprint(c, "250 OK\r\n")
				case l == "GETINFO ip-to-country/80.1.1.1":
					m.Lock()
					v := cc
					m.Unlock()
					if v == "nl" {
						v = "us"
					}
					fmt.Fprintf(c, "250 ip-to-country/80.1.1.1=%s\r\n", v)
				case l == "SIGNAL SHUTDOWN":
					fmt.Fprint(c, "250 OK\r\n")
					os.Exit(0)
				default:
					fmt.Fprintln(out, "unexpected command")
					fmt.Fprint(c, "551 No\r\n")
				}
			}
		}(c)
	}
}

func TestRegionScanIsolatedManagerControlAndTLS(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX fixture launcher only")
	}
	root := t.TempDir()
	main := filepath.Join(root, "preferences")
	runtimeDir := filepath.Join(root, "session")
	engine := filepath.Join(root, "tor")
	for _, p := range []string{main, runtimeDir, filepath.Join(root, "pluggable_transports")} {
		if e := os.MkdirAll(p, 0700); e != nil {
			t.Fatal(e)
		}
	}
	if e := os.WriteFile(filepath.Join(root, "pluggable_transports", "lyrebird"), []byte("fixture only"), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(engine, []byte("#!/bin/sh\nexec \"$EMBER_REGION_TEST_EXE\" -test.run '^TestRegionDiagnosticChildFixture$' -- \"$@\"\n"), 0700); e != nil {
		t.Fatal(e)
	}
	exe, _ := os.Executable()
	t.Setenv("EMBER_REGION_TEST_EXE", exe)
	t.Setenv("EMBER_REGION_HELPER", "1")
	var hits atomic.Int32
	var inFlight atomic.Int32
	bothProbing := make(chan struct{})
	var once sync.Once
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.com" || r.URL.Path != "/api/ip" {
			t.Error("wrong endpoint")
		}
		hits.Add(1)
		if inFlight.Add(1) == 2 {
			once.Do(func() { close(bothProbing) })
		}
		defer inFlight.Add(-1)
		select {
		case <-bothProbing:
		case <-r.Context().Done():
			return
		case <-time.After(3 * time.Second):
			t.Error("two isolated lanes did not both reach TLS")
			return
		}
		fmt.Fprint(w, `{"IsTor":true,"IP":"80.1.1.1"}`)
	}))
	defer srv.Close()
	t.Setenv("EMBER_REGION_UPSTREAM", srv.Listener.Addr().String())
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	probe := func(ctx context.Context, port int, id string) (exitSample, error) {
		u := &url.URL{Scheme: "socks5h", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), User: url.UserPassword(id, "diag")}
		tr := &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: roots}}
		defer tr.CloseIdleConnections()
		return readExitSample(ctx, &http.Client{Transport: tr}, "https://example.com/api/ip")
	}
	for _, cache := range []string{"region-check-cache", "region-check-cache-1"} {
		n := filepath.Join(main, cache, "tor-local", "network")
		if e := os.MkdirAll(n, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(n, "warm-test"), []byte(cache), 0600); e != nil {
			t.Fatal(e)
		}
	}
	rows := scanRows("queued")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if e := runWindowsRegionCheck(ctx, engine, runtimeDir, main, Settings{Bridge: fixtureBridge, Region: "fi"}, func(cc string, r scanRow, _ string) {
		if cc != "" {
			rows[cc] = r
		}
	}, probe); e != nil {
		t.Fatal(e)
	}
	for _, cc := range []string{"de", "fi", "ca"} {
		if r := rows[cc]; r.Status != "ok" || r.MS < 1 || r.At == 0 {
			t.Fatal(cc, r)
		}
	}
	if r := rows["nl"]; r.Status != "error" || r.MS != 0 || r.At != 0 {
		t.Fatal(r)
	}
	if hits.Load() != 5 {
		t.Fatal("unexpected sample count", hits.Load())
	}
	if f, _ := os.ReadDir(runtimeDir); len(f) != 0 {
		t.Fatal("private run files left over")
	}
	for _, cache := range []string{"region-check-cache", "region-check-cache-1"} {
		b, e := os.ReadFile(filepath.Join(main, cache, "tor-local", "network", "warm-test"))
		if e != nil || string(b) != cache {
			t.Fatal("diagnostic cache collision", cache, e)
		}
	}
	if _, e := os.Stat(filepath.Join(main, "tor-local")); !os.IsNotExist(e) {
		t.Fatal("wrote to main Tor directory")
	}
}

func TestExitRejectsUnsafeAddressesBeforeControl(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "fe80::1%eth0", "10.0.0.1"} {
		if exitMatches(nil, netip.MustParseAddr(raw), "de") {
			t.Fatal(raw)
		}
	}
}

// A failed or never-ready second lane must not take countries away from the
// healthy lane, stall completion, or require the active proxy.
func TestScanLaneDegradation(t *testing.T) {
	for _, neverReady := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		seen := map[string]int{}
		err := scanInLanes(ctx, func(cc string, row scanRow, _ string) {
			if row.Status == "ok" {
				seen[cc]++
			}
		}, func(ctx context.Context, lane int, progress func(string), serve scanLaneReady) error {
			if lane == 1 {
				if neverReady {
					<-ctx.Done()
					return ctx.Err()
				}
				return errors.New("secondary bootstrap unavailable")
			}
			serve(ctx, func(string) scanRow { return scanRow{Status: "ok", MS: 17, At: 1} })
			return nil
		})
		cancel()
		if err != nil || len(seen) != 4 {
			t.Fatal(err, seen)
		}
		for _, v := range seen {
			if v != 1 {
				t.Fatal("duplicate measurement", seen)
			}
		}
	}
}

func TestScanParallelCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started := make(chan string, 4)
	done := make(chan error, 1)
	var terminal atomic.Int32
	go func() {
		done <- scanInLanes(ctx, func(_ string, row scanRow, _ string) {
			if row.Status != "running" {
				terminal.Add(1)
			}
		}, func(lctx context.Context, _ int, _ func(string), serve scanLaneReady) error {
			serve(lctx, func(cc string) scanRow { started <- cc; <-lctx.Done(); return scanRow{Status: "ok", MS: 99} })
			return lctx.Err()
		})
	}()
	countries := map[string]bool{}
	for i := 0; i < 2; i++ {
		select {
		case cc := <-started:
			countries[cc] = true
		case <-time.After(2 * time.Second):
			t.Fatal("expected two independent active lanes")
		}
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) || len(countries) != 2 || terminal.Load() != 0 {
			t.Fatal(e, countries, terminal.Load())
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not stop both lanes")
	}
}
