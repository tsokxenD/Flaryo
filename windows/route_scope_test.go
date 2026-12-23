package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestFaceitDirectLiveDomainScopes(t *testing.T) {
	r := newRelay()
	defer r.shutdown()
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, "direct") }))
	defer direct.Close()
	tor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { fmt.Fprint(w, "proxy") }))
	defer tor.Close()
	r.dialDirect = func(ctx context.Context, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", direct.Listener.Addr().String())
	}
	r.dialTor = func(ctx context.Context, _ int, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", tor.Listener.Addr().String())
	}
	r.setPort(9999)
	px := httptest.NewServer(r.windowsProxy())
	defer px.Close()
	u, _ := url.Parse(px.URL)
	tr := &http.Transport{Proxy: http.ProxyURL(u)}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 2 * time.Second}
	a := &application{cfg: configDefaults(), data: t.TempDir(), router: r, origin: "http://127.0.0.1:8223", prefix: "/token/"}
	set := func(host string, enabled bool) {
		t.Helper()
		q := httptest.NewRequest("POST", a.origin+a.prefix+"api/action", strings.NewReader(fmt.Sprintf(`{"op":"siteSet","host":%q,"enabled":%t}`, host, enabled)))
		q.Header.Set("Origin", a.origin)
		q.Header.Set("X-Emberlane-Request", "1")
		q.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.serve(w, q)
		if w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
	check := func(host, want string) {
		t.Helper()
		res, e := client.Get("http://" + host + "/")
		if e != nil {
			t.Fatal(e)
		}
		body, e := io.ReadAll(res.Body)
		res.Body.Close()
		if e != nil || string(body) != want {
			t.Fatalf("%s: expected %s; received %s", host, want, body)
		}
	}
	set("faceit.com", true)
	check("faceit.com", "direct")
	check("www.faceit.com", "proxy")
	set("*.faceit.com", true)
	check("faceit.com", "direct")
	check("www.faceit.com", "direct")
	check("api.faceit.com", "direct")
	for _, host := range []string{"notfaceit.com", "faceit.com.attacker.test", "foreign-cdn.example"} {
		check(host, "proxy")
	}
	conf, e := loadSettings(a.data)
	if e != nil || len(conf.Rules) != 1 || !conf.Rules[0].Subdomains {
		t.Fatal("scope lost after reload", e, conf.Rules)
	}
	if _, e := a.toggleSite("api.faceit.com"); e == nil {
		t.Fatal("overlay removed a broader rule")
	}
	// A FACEIT web shortcut must add the explicitly displayed first-party
	// resource hosts via the same API used by the app, without changing
	// existing exact/wildcard semantics or routing lookalike CDNs directly.
	for _, h := range []string{"cdn-frontend.faceit-cdn.net", "assets.faceit-cdn.net"} {
		check(h, "proxy")
	}
	q := httptest.NewRequest("POST", a.origin+a.prefix+"api/action", strings.NewReader(`{"op":"applySetupRoutes","hosts":["*.faceit.com","cdn-frontend.faceit-cdn.net","assets.faceit-cdn.net"],"paths":[]}`))
	q.Header.Set("Origin", a.origin)
	q.Header.Set("X-Emberlane-Request", "1")
	q.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.serve(w, q)
	if w.Code != 200 {
		t.Fatalf("explicit FACEIT host group: %d %s", w.Code, w.Body.String())
	}
	for _, h := range []string{"accounts.faceit.com", "www.faceit.com", "cdn-frontend.faceit-cdn.net", "assets.faceit-cdn.net"} {
		check(h, "direct")
	}
	for _, h := range []string{"third-party-cdn.example", "arbitrary.faceit-cdn.net", "assets.faceit-cdn.net.example", "elsewhere.example"} {
		check(h, "proxy")
	}
	set("*.faceit.com", false)
	check("api.faceit.com", "proxy")
	set("assets.faceit-cdn.net", false)
	check("assets.faceit-cdn.net", "proxy")
	check("cdn-frontend.faceit-cdn.net", "direct")
}
func TestScopedAppVersionsAndRenderer(t *testing.T) {
	home := `C:\Users\Me\AppData\Local`
	old := home + `\FACEIT\app-1.2.3\FACEIT.exe`
	current := home + `\FACEIT\app-2.0.0\FACEIT.exe`
	if routeAppKey(old, home) != routeAppKey(current, home) {
		t.Fatal("same installation lost")
	}
	for _, p := range []string{home + `\Other\app-2.0.0\FACEIT.exe`, home + `\FACEIT\app-2.0.0\FACEITService.exe`, home + `\FACEIT\app-2.0.0\Update.exe`, home + `\FACEIT AC\faceit.exe`, home + `\Programs\FACEIT\FACEIT.exe`, `C:\Users\Other\AppData\Local\FACEIT\app-2.0.0\FACEIT.exe`} {
		if routeAppKey(old, home) == routeAppKey(p, home) {
			t.Fatal("other app matched", p)
		}
	}
	a := `C:\Program Files\Vendor\FACEIT.exe`
	helper := `C:\Program Files\Vendor\bin\QtWebEngineProcess.exe`
	proc := map[uint32]ownerProcess{30: {helper, 20, 3}, 20: {helper, 10, 2}, 10: {a, 1, 1}}
	fn := func(id uint32) (ownerProcess, bool) { v, ok := proc[id]; return v, ok }
	goDirect := func() bool { return scopedRenderer(30, helper, []string{a}, fn, strings.EqualFold) }
	if !goDirect() {
		t.Fatal("expected verified bundled helper direct")
	}
	proc[10] = ownerProcess{a, 1, 4}
	if goDirect() {
		t.Fatal("reused PID should fail")
	}
	proc[10] = ownerProcess{a, 1, 1}
	proc[20] = ownerProcess{`C:\Other\QtWebEngineProcess.exe`, 10, 2}
	if goDirect() {
		t.Fatal("unexpected intermediary")
	}
	proc[20] = ownerProcess{helper, 30, 2}
	if goDirect() {
		t.Fatal("circular hierarchy")
	}
	for _, p := range []string{`C:\Program Files\VendorX\bin\QtWebEngineProcess.exe`, `C:\Program Files\Vendor\FACEITService.exe`, `C:\Program Files\Vendor\game.exe`, `C:\Shared\msedgewebview2.exe`} {
		if embeddedHelper(p, a) {
			t.Fatal("unexpected helper", p)
		}
	}
}
func TestRouteIPv6MappedSocketOwner(t *testing.T) {
	c := netip.MustParseAddrPort("127.0.0.1:1151")
	s := netip.MustParseAddrPort("127.0.0.1:8076")
	table := make([]byte, 60)
	binary.LittleEndian.PutUint32(table, 1)
	r := table[4:]
	ca, sa := c.Addr().As16(), s.Addr().As16()
	copy(r[:16], ca[:])
	copy(r[24:40], sa[:])
	binary.BigEndian.PutUint16(r[20:22], c.Port())
	binary.BigEndian.PutUint16(r[44:46], s.Port())
	binary.LittleEndian.PutUint32(r[48:52], 5)
	binary.LittleEndian.PutUint32(r[52:56], 721)
	if x := appClientPID6(table, c, s); x != 721 {
		t.Fatal(x)
	}
	if x := appClientPID6(table, s, c); x != 0 {
		t.Fatal("matched reverse row")
	}
	duplicate := append(append([]byte{}, table...), r...)
	binary.LittleEndian.PutUint32(duplicate, 2)
	binary.LittleEndian.PutUint32(duplicate[60+52:], 722)
	if x := appClientPID6(duplicate, c, s); x != 0 {
		t.Fatal("ambiguous owners")
	}
	for _, bad := range [][]byte{table[:59], nil} {
		if x := appClientPID6(bad, c, s); x != 0 {
			t.Fatal("accepted malformed")
		}
	}
}
