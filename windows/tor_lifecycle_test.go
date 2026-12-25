package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestMoatFallbackAndRejection(t *testing.T) {
	for _, tc := range []struct {
		name     string
		code     int
		reply    string
		ok       bool
		requests int
	}{
		{"no-local", 200, `{"settings":[]}`, true, 2},
		{"country-unknown", 406, `{}`, true, 2},
		{"jsonapi-country-unknown", 200, `{"errors":[{"code":"406"}]}`, true, 2},
		{"jsonapi-rate-limited", 200, `{"errors":[{"status":"429"}]}`, false, 1},
		{"captcha", 200, `{"error":"CAPTCHA required"}`, false, 1},
		{"server-error", 503, `{}`, false, 1},
		{"captive HTML", 200, `<html>Login</html>`, false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				if r.Method != "POST" || r.Header.Get("Content-Type") != "application/vnd.api+json" {
					t.Error("wrong protocol")
				}
				var data map[string]any
				_ = json.NewDecoder(r.Body).Decode(&data)
				if _, specifiesCountry := data["country"]; specifiesCountry {
					t.Error("sent exit as client location")
				}
				if r.URL.Path == "/settings" {
					w.WriteHeader(tc.code)
					fmt.Fprint(w, tc.reply)
					return
				}
				if r.URL.Path != "/defaults" {
					t.Error(r.URL.Path)
				}
				fmt.Fprintf(w, `{"settings":[{"bridges":{"type":"webtunnel","bridge_strings":[%q]}}]}`, fixtureBridge)
			}))
			defer server.Close()
			lines, err := retrieveBridges(context.Background(), server.Client(), server.URL+"/")
			if (err == nil) != tc.ok || tc.ok && len(lines) != 1 || int(count.Load()) != tc.requests {
				t.Fatalf("expected success=%v requests=%d; got err=%v requests=%d", tc.ok, tc.requests, err, count.Load())
			}
		})
	}
}
func TestBridgeCacheTTLAndConfig(t *testing.T) {
	root := t.TempDir()
	now := time.Now().UTC().Truncate(time.Second)
	reversed := strings.Replace(fixtureBridge, "url=https://bridge.example.test/authorized ver=0.0.1", "ver=0.0.1 url=https://bridge.example.test/authorized", 1)
	if _, err := bridgeLine(reversed + " sni-imitation=edge.example.org addr=1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	if _, err := bridgeLine(reversed + " addr=127.0.0.1"); err == nil {
		t.Fatal("accepted local PT destination")
	}
	if _, err := bridgeLine(reversed); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{strings.Replace(fixtureBridge, "ver=0.0.1", "url=https://bad.example", 1), strings.Replace(fixtureBridge, "ver=0.0.1", "unsupported=1", 1)} {
		if _, e := bridgeLine(s); e == nil {
			t.Error("accepted invalid option")
		}
	}
	saveBridgeCache(root, now, []string{"not a bridge", reversed})
	if got := cachedBridges(root, now); len(got) != 1 || got[0] != reversed {
		t.Fatal("unexpected cache content")
	}
	if got := cachedBridges(root, now.Add(bridgeLifetime+time.Second)); len(got) != 0 {
		t.Fatal("expired cache used")
	}
	if got := cachedBridges(root, now.Add(-1*time.Hour)); len(got) != 0 {
		t.Fatal("future cache used")
	}
	saveBridgeCache(root, now.Add(time.Minute), []string{fixtureBridge})
	if got := cachedBridges(root, now.Add(time.Minute)); len(got) != 1 || got[0] != fixtureBridge {
		t.Fatal("replacement did not persist")
	}
	if err := os.WriteFile(filepath.Join(root, "webtunnel-cache.json"), bytes.Repeat([]byte("x"), 8200), 0600); err != nil {
		t.Fatal(err)
	}
	if len(cachedBridges(root, now)) != 0 {
		t.Fatal("oversize cache was not discarded")
	}

	exeDir := filepath.Join(root, "Program Files", "Emberlane", "tor")
	pt := filepath.Join(exeDir, "pluggable_transports")
	if e := os.MkdirAll(pt, 0700); e != nil {
		t.Fatal(e)
	}
	exe := filepath.Join(exeDir, "tor"+exeSuffix())
	_ = os.WriteFile(exe, []byte("fixture"), 0700)
	_ = os.WriteFile(filepath.Join(pt, "lyrebird"+exeSuffix()), []byte("fixture"), 0700)
	network := filepath.Join(root, "permanent state", "network")
	conf, _, _, err := makeTorConfig(root, exe, "de", []string{fixtureBridge}, network)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(conf.file)
	cfg := string(raw)
	if !strings.Contains(cfg, "DataDirectory "+quoted(network)) || !strings.Contains(cfg, "exec pluggable_transports/lyrebird") || !strings.Contains(cfg, "UseBridges 1") {
		t.Fatal("bad cached config or executable directory handling")
	}
}

func TestTorControlWaitsForCircuitAndLocalSOCKS(t *testing.T) {
	for _, tc := range []struct {
		phase, est int
		socks      string
		want       int
	}{{99, 1, "127.0.0.1:12000", 0}, {100, 0, "127.0.0.1:12000", 0}, {100, 1, "0.0.0.0:12000", 0}, {100, 1, "127.0.0.1:12000", 12000}} {
		c, d := net.Pipe()
		go func() {
			defer d.Close()
			_, _ = bufio.NewReader(d).ReadString('\n')
			fmt.Fprintf(d, "250-status/bootstrap-phase=NOTICE BOOTSTRAP PROGRESS=%d TAG=example\r\n250-status/circuit-established=%d\r\n250 net/listeners/socks=%q\r\n", tc.phase, tc.est, tc.socks)
		}()
		ctrl := torControl{c, bufio.NewReader(c)}
		_, port, err := ctrl.state()
		c.Close()
		if err != nil || port != tc.want {
			t.Fatalf("unverified readiness: %v %v", port, err)
		}
	}
}

// Re-enter the test executable in a child process. This tests real process
// ownership, control authentication, and stop/start ordering WITHOUT connecting
// to Tor or using/transmitting any real bridge addresses.
func TestEmberTorFixtureProcess(t *testing.T) {
	if os.Getenv("EMBERLANE_TOR_HELPER_TEST") != "1" {
		return
	}
	cf := os.Args[len(os.Args)-1]
	raw, e := os.ReadFile(cf)
	if e != nil {
		os.Exit(2)
	}
	kv := map[string]string{}
	for _, s := range strings.Split(string(raw), "\n") {
		k, v, _ := strings.Cut(s, " ")
		if z, err := strconv.Unquote(v); err == nil {
			v = z
		}
		kv[k] = v
	}
	lock, e := os.OpenFile(filepath.Join(kv["DataDirectory"], "test.lock"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		os.Exit(3)
	}
	_ = lock.Close()
	defer os.Remove(filepath.Join(kv["DataDirectory"], "test.lock"))
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		os.Exit(4)
	}
	defer l.Close()
	so, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		os.Exit(5)
	}
	defer so.Close()
	_ = os.WriteFile(kv["CookieAuthFile"], bytes.Repeat([]byte{'x'}, 32), 0600)
	_ = os.WriteFile(kv["ControlPortWriteToFile"], []byte("PORT="+l.Addr().String()), 0600)
	c, e := l.Accept()
	if e != nil {
		os.Exit(6)
	}
	defer c.Close()
	r := bufio.NewScanner(c)
	if !r.Scan() || r.Text() != "AUTHENTICATE "+hex.EncodeToString(bytes.Repeat([]byte{'x'}, 32)) {
		os.Exit(7)
	}
	fmt.Fprint(c, "250 OK\r\n")
	for r.Scan() {
		switch {
		case strings.HasPrefix(r.Text(), "GETINFO "):
			fmt.Fprintf(c, "250-status/bootstrap-phase=NOTICE BOOTSTRAP PROGRESS=100 TAG=done\r\n250-status/circuit-established=1\r\n250-net/listeners/socks=%q\r\n250 OK\r\n", so.Addr().String())
		case r.Text() == "SIGNAL SHUTDOWN":
			fmt.Fprint(c, "250 OK\r\n")
			return
		default:
			os.Exit(8)
		}
	}
}
func TestTorProcessLifecycleAndImmediateRestart(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX test process launcher; protocol tests run on Windows too")
	}
	root := t.TempDir()
	engine := filepath.Join(root, "tor")
	_ = os.MkdirAll(filepath.Join(root, "pluggable_transports"), 0700)
	_ = os.WriteFile(filepath.Join(root, "pluggable_transports", "lyrebird"), []byte("fixture"), 0700)
	if e := os.WriteFile(engine, []byte("#!/bin/sh\nexec \"$EMBERLANE_TOR_TEST_EXE\" -test.run '^TestEmberTorFixtureProcess$' -- \"$@\"\n"), 0700); e != nil {
		t.Fatal(e)
	}
	testexe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	t.Setenv("EMBERLANE_TOR_TEST_EXE", testexe)
	t.Setenv("EMBERLANE_TOR_HELPER_TEST", "1")
	persist := filepath.Join(root, "tor-local")
	_ = os.MkdirAll(persist, 0700)
	saveBridgeCache(persist, time.Now(), []string{fixtureBridge})
	relay := newRelay()
	defer relay.shutdown()
	manager := newTor(root, engine, relay, root)
	defer manager.stop()
	for i, cfg := range []Settings{{Region: "auto"}, {Region: "auto", Bridge: fixtureBridge}} {
		manager.start(cfg)
		until := time.Now().Add(6 * time.Second)
		for manager.snapshot().State != "ready" && time.Now().Before(until) {
			if s := manager.snapshot(); s.State == "failed" {
				t.Fatal(s.Message)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if manager.snapshot().State != "ready" {
			t.Fatal("failed to authenticate with fixture process")
		}
		files, err := filepath.Glob(filepath.Join(root, "tor-run-*", "torrc"))
		if err != nil || len(files) != 1 {
			t.Fatal("missing active process configuration")
		}
		torrc, err := os.ReadFile(files[0])
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := preferredBridgeLines(cfg.Bridge)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, v := range strings.Split(string(torrc), "\n") {
			if strings.HasPrefix(v, "Bridge ") {
				got = append(got, strings.TrimPrefix(v, "Bridge "))
			}
		}
		if i == 0 {
			want = []string{fixtureBridge}
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") || len(got) != 1 {
			t.Fatal("Tor child received the wrong active bridge set")
		}
		manager.stop()
		if manager.snapshot().State != "off" {
			t.Error("not off")
		}
	}
	// Wait until canceled process releases lock before TempDir cleanup.
	select {
	case manager.runner <- struct{}{}:
		<-manager.runner
	case <-time.After(4 * time.Second):
		t.Fatal("child still active")
	}
}

// Optional native integration QA. This uses a real Tor binary with networking
// explicitly disabled: it validates the generated torrc and authenticates to
// Tor's real control protocol, without distributing or contacting any bridge.
func TestNativeTorOfflineValidation(t *testing.T) {
	source := os.Getenv("EMBERLANE_QA_TOR_BINARY")
	if source == "" {
		t.Skip("set EMBERLANE_QA_TOR_BINARY to a verified Tor executable")
	}
	root := t.TempDir()
	binDir := filepath.Join(root, "Program Files", "Emberlane", "tor")
	pt := filepath.Join(binDir, "pluggable_transports")
	if e := os.MkdirAll(pt, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	engine := filepath.Join(binDir, "tor"+exeSuffix())
	if e = os.WriteFile(engine, raw, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(pt, "lyrebird"+exeSuffix()), []byte("unused with DisableNetwork 1"), 0700); e != nil {
		t.Fatal(e)
	}
	cfg, port, cookie, e := makeTorConfig(root, engine, "auto", []string{fixtureBridge}, filepath.Join(root, "local state", "network"))
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	verify := exec.CommandContext(ctx, engine, "--verify-config", "-f", cfg.file, "--DisableNetwork", "1")
	verify.Dir = binDir
	if out, e := verify.CombinedOutput(); e != nil {
		t.Fatalf("native torrc validation failed: %v %s", e, out)
	}
	cmd := exec.CommandContext(ctx, engine, "-f", cfg.file, "--DisableNetwork", "1")
	cmd.Dir = binDir
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	for ctx.Err() == nil {
		c, err := openControl(port, cookie)
		if err != nil {
			time.Sleep(30 * time.Millisecond)
			continue
		}
		defer c.conn.Close()
		rows, err := c.command("GETCONF DisableNetwork")
		if err != nil || len(rows) != 1 || rows[0] != "DisableNetwork=1" {
			t.Fatalf("native control response: %q %v", rows, err)
		}
		p, socks, err := c.state()
		if err != nil || p >= 100 || socks != 0 {
			t.Fatalf("offline shown as connected %d %d %v", p, socks, err)
		}
		return
	}
	t.Fatal("native control listener/cookie did not become available")
}

func TestBridgeBatchOfficialPasteAndValidation(t *testing.T) {
	second := strings.Replace(fixtureBridge, "/authorized", "/second", 1)
	batch, err := bridgeLines("\r\nBridge " + fixtureBridge + "\r\n\r\n" + second + "\r\n" + fixtureBridge)
	if err != nil || len(batch) != 2 || batch[0] != fixtureBridge || batch[1] != second {
		t.Fatalf("unexpected normalized bridge list length %d: %v", len(batch), err)
	}
	if batch, err = bridgeLines(fixtureBridge + "\nsnowflake 192.0.2.1:443"); err == nil || batch != nil {
		t.Fatal("unsafe partial mixed transport import")
	}
	if _, err = bridgeLines(strings.Repeat("x", maxBridgeBatch*1024+1)); err == nil {
		t.Fatal("oversize accepted")
	}
	root := t.TempDir()
	now := time.Now().UTC()
	saveBridgeCache(root, now.Add(-10*24*time.Hour), []string{fixtureBridge})
	if len(cachedBridges(root, now)) != 0 || len(cachedBridgesFor(root, now, 28*24*time.Hour)) != 1 {
		t.Fatal("stale bridge cannot be tried only after fetch failure")
	}
	if len(cachedBridgesFor(root, now.Add(20*24*time.Hour), 28*24*time.Hour)) != 0 {
		t.Fatal("long-expired bridge was accepted")
	}
}

func TestBridgeDiscoveryRetryOnlyTemporary(t *testing.T) {
	t.Run("temporary retry succeeds", func(t *testing.T) {
		calls := 0
		batch, err := discoverBridges(context.Background(), func(context.Context) ([]string, error) {
			calls++
			if calls == 1 {
				return nil, &bridgeFetchError{Kind: "server", Message: "service busy", Temporary: true}
			}
			return []string{fixtureBridge}, nil
		})
		if err != nil || len(batch) != 1 || calls != 2 {
			t.Fatal("temporary error did not retry")
		}
	})
	for _, code := range []string{"denied", "rate", "tls", "dns", "empty", "response"} {
		t.Run(code, func(t *testing.T) {
			calls := 0
			_, err := discoverBridges(context.Background(), func(context.Context) ([]string, error) {
				calls++
				return nil, &bridgeFetchError{Kind: code, Message: "do not retry"}
			})
			if err == nil || calls != 1 {
				t.Fatalf("permanent error got %d attempts", calls)
			}
		})
	}
	t.Run("cancel before retry", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		calls := 0
		_, err := discoverBridges(ctx, func(context.Context) ([]string, error) {
			calls++
			cancel()
			return nil, bridgeNetError(context.DeadlineExceeded)
		})
		if err != context.Canceled || calls != 1 {
			t.Fatalf("cancellation made %d attempts and err=%v", calls, err)
		}
	})
}

func TestBridgeDiagnosticsDoNotRevealNetworkInternals(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
		temp bool
	}{
		{&net.DNSError{Err: "private-note", Name: "private-host.example", IsNotFound: true}, "dns", false},
		{&tls.CertificateVerificationError{Err: errors.New("private-note")}, "tls", false},
		{tls.RecordHeaderError{Msg: "private-note"}, "tls", false},
		{context.DeadlineExceeded, "timeout", true},
		{errors.New("private-note"), "network", true},
	} {
		wrapped := bridgeNetError(c.err)
		var f *bridgeFetchError
		if !errors.As(wrapped, &f) || f.Kind != c.want || f.Temporary != c.temp || strings.Contains(f.Message, "private-") {
			t.Fatalf("bad %q classification", c.want)
		}
	}
}

func TestTorReadyNoticeIsJustAWakeAndNotState(t *testing.T) {
	d := &torDiagnosis{wake: make(chan struct{}, 1)}
	_, _ = d.Write([]byte("unrelated notice Bootstra"))
	select {
	case <-d.wake:
		t.Fatal("partial status launched a readiness check")
	default:
	}
	_, _ = d.Write([]byte("pped 100% (done)"))
	select {
	case <-d.wake:
	default:
		t.Fatal("complete notice did not wake the control poll")
	}
	if d.last != "" {
		t.Fatal("raw notice was retained")
	}

	r := newRelay()
	defer r.shutdown()
	manager := newTor(t.TempDir(), "fixture", r)
	called := 0
	manager.onState = func() { called++; _ = manager.snapshot() }
	if !manager.update(0, "ready", "mock", 100, 14901) || called != 1 {
		t.Fatal("new ready state not published under released lock")
	}
	if !manager.update(0, "ready", "mock progress", 100, 14901) || called != 1 {
		t.Fatal("same readiness state sent duplicate wake")
	}
	if manager.update(9, "ready", "stale process", 100, 14902) || called != 1 {
		t.Fatal("stale connection notified")
	}
}

func TestOfficialDefaultsCanOfferADifferentWebTunnelBatch(t *testing.T) {
	duplicate := strings.Replace(fixtureBridge, "192.0.2.99:443", "[2001:db8::13]:443", 1)
	duplicate = strings.Replace(duplicate, "url=https://bridge.example.test/authorized ver=0.0.1", "ver=0.0.1 url=https://bridge.example.test/authorized", 1)
	alternative := strings.Replace(fixtureBridge, "/authorized", "/alternative", 1)
	calls := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.URL.Path
		switch r.URL.Path {
		case "/settings":
			fmt.Fprintf(w, `{"settings":[{"bridges":{"type":"webtunnel","bridge_strings":[%q]}}]}`, fixtureBridge)
		case "/defaults":
			fmt.Fprintf(w, `{"settings":[{"bridges":{"type":"webtunnel","bridge_strings":[%q,%q]}}]}`, duplicate, alternative)
		default:
			t.Error("unknown Moat path")
		}
	}))
	defer srv.Close()
	selected := ""
	waiting := func(p string) { selected = p }
	have, e := retrieveBridgeCandidates(context.Background(), srv.Client(), srv.URL+"/", false, waiting)
	if e != nil || selected != "settings" || len(have) != 1 || <-calls != "/settings" {
		t.Fatalf("wrong initial settings dispatch: %q %v", selected, e)
	}
	other, e := retrieveBridgeCandidates(context.Background(), srv.Client(), srv.URL+"/", true, waiting)
	if e != nil || selected != "defaults" || len(other) != 2 || <-calls != "/defaults" {
		t.Fatalf("wrong defaults dispatch: %q %v", selected, e)
	}
	next := newBridgeCandidates(other, have)
	if len(next) != 1 || next[0] != alternative {
		t.Fatal("second attempt contained an already used bridge or lost the fresh one")
	}
}

func TestCachedBridgeFailureAvoidsRepeatingOnlySameShortLivedBatch(t *testing.T) {
	r := newRelay()
	defer r.shutdown()
	manager := newTor(t.TempDir(), "", r)
	at := time.Unix(1700000000, 0)
	second := strings.Replace(fixtureBridge, "/authorized", "/second", 1)
	lines := []string{fixtureBridge, second}
	if manager.skipRecentlyFailedCache("de", lines, at) {
		t.Fatal("first warm start was skipped")
	}
	manager.rememberCachedFailure("de", lines, at)
	if !manager.skipRecentlyFailedCache("de", []string{second, fixtureBridge}, at.Add(5*time.Second)) {
		t.Fatal("identical failed warm route was retried")
	}
	if manager.skipRecentlyFailedCache("fr", lines, at.Add(time.Second)) ||
		manager.skipRecentlyFailedCache("de", []string{second}, at.Add(time.Second)) ||
		manager.skipRecentlyFailedCache("de", nil, at.Add(time.Second)) ||
		manager.skipRecentlyFailedCache("de", lines, at.Add(bridgeFailureCooldown)) ||
		manager.skipRecentlyFailedCache("de", lines, at.Add(-time.Second)) {
		t.Fatal("new profile, changed batch or earlier/expired timestamp wrongly skipped")
	}
}
