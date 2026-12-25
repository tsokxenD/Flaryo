package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var bootstrapRE = regexp.MustCompile(`PROGRESS=([0-9]{1,3})`)

type TorState struct {
	State    string `json:"state"`
	Message  string `json:"message"`
	Progress int    `json:"progress"`
	Engine   bool   `json:"engine"`
	Region   string `json:"region"`
	Failure  string `json:"failure,omitempty"`
}
type torManager struct {
	mu                       sync.Mutex
	state                    TorState
	gen                      uint64
	cancel                   context.CancelFunc
	relay                    *relay
	root, engine, persistent string
	runner                   chan struct{}
	cachedFailure            recentBridgeFailure
	profileAuth              profileAuth
	onState                  func() // Assigned once before start; callback must not block.
}

func newTor(root, engine string, relay *relay, storage ...string) *torManager {
	persistent := root
	if len(storage) > 0 && storage[0] != "" {
		persistent = storage[0]
	}
	return &torManager{root: root, engine: engine, persistent: persistent, runner: make(chan struct{}, 1), relay: relay, state: TorState{State: "off", Message: "Готово к запуску.", Engine: engine != "", Region: "auto"}}
}
func (t *torManager) snapshot() TorState { t.mu.Lock(); defer t.mu.Unlock(); return t.state }
func (t *torManager) inUse() bool {
	s := t.snapshot().State
	return s == "ready" || s == "bridge" || s == "connecting"
}
func (t *torManager) stop() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.gen++
	if t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	t.relay.setPort(0)
	t.state = TorState{State: "off", Message: "Прокси выключен.", Engine: t.engine != "", Region: t.state.Region}
}
func (t *torManager) start(cfg Settings) {
	t.mu.Lock()
	if t.cancel != nil {
		t.mu.Unlock()
		return
	}
	t.gen++
	g := t.gen
	t.relay.setPort(0)
	if t.engine == "" {
		t.state = TorState{State: "failed", Message: "Не хватает файлов подключения. Переустанови Flaryo.", Region: cfg.Region}
		t.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.state = TorState{State: "bridge", Message: "Готовим подключение…", Engine: true, Region: cfg.Region}
	t.mu.Unlock()
	go t.run(ctx, g, cfg)
}
func (t *torManager) update(g uint64, state, msg string, p, port int, failure ...string) bool {
	t.mu.Lock()
	if g != t.gen {
		t.mu.Unlock()
		return false
	}
	changed := t.state.State != state
	t.state.State = state
	t.state.Message = msg
	t.state.Progress = p
	t.state.Failure = ""
	if len(failure) > 0 {
		t.state.Failure = failure[0]
	}
	t.relay.setPort(port)
	if state == "failed" && t.cancel != nil {
		t.cancel()
		t.cancel = nil
	}
	notify := t.onState
	t.mu.Unlock()
	if changed && notify != nil {
		notify()
	}
	return true
}

// Keep only a short-lived digest, not bridge URLs. This is intentionally scoped
// to the selected exit profile and exact current batch, and never applies to a
// manually selected bridge. An unfinished, canceled or local failure isn't
// evidence that the cached bridges could not establish a network route.
const bridgeFailureCooldown = 55 * time.Second

type recentBridgeFailure struct {
	batch [32]byte
	at    time.Time
}

func bridgeBatchDigest(region string, lines []string) [32]byte {
	b := append([]string(nil), lines...)
	sort.Strings(b)
	return sha256.Sum256([]byte(region + "\x00" + strings.Join(b, "\x00")))
}
func (t *torManager) rememberCachedFailure(region string, lines []string, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cachedFailure = recentBridgeFailure{bridgeBatchDigest(region, lines), at}
}
func (t *torManager) skipRecentlyFailedCache(region string, lines []string, at time.Time) bool {
	if len(lines) == 0 {
		return false
	}
	t.mu.Lock()
	f := t.cachedFailure
	t.mu.Unlock()
	age := at.Sub(f.at)
	return age >= 0 && age < bridgeFailureCooldown && f.batch == bridgeBatchDigest(region, lines)
}

// Only one Tor may hold the persistent state directory's lock at a time.
// Serialize asynchronous stop/start (including an immediate region switch).
func (t *torManager) run(ctx context.Context, g uint64, cfg Settings) {
	select {
	case t.runner <- struct{}{}:
		defer func() { <-t.runner }()
	case <-ctx.Done():
		return
	}
	if ctx.Err() != nil {
		return
	}
	fail := func(msg string, failure ...string) {
		if ctx.Err() == nil {
			t.update(g, "failed", msg, 0, 0, failure...)
		}
	}
	persist := filepath.Join(t.persistent, "tor-local")
	if e := os.MkdirAll(persist, 0700); e != nil {
		fail("Нет доступа к папке подключения.")
		return
	}
	// With no explicit user override, bootstrap the public pair bundled in
	// this build before touching any cached or online distribution source.
	first, manual, err := preferredBridgeLines(cfg.Bridge)
	if err != nil {
		if manual {
			fail("Сохранённые мосты имеют неподдерживаемый формат.", "manual-format")
		} else {
			fail("Встроенные настройки повреждены. Переустанови Flaryo.")
		}
		return
	}
	if manual {
		_, _, msg := t.attempt(ctx, g, cfg, persist, first, false, nil)
		fail(msg, "manual-connect")
		return
	}
	cached := newBridgeCandidates(cachedBridges(persist, time.Now()), first)
	cacheFailed := t.skipRecentlyFailedCache(cfg.Region, cached, time.Now())
	if len(cached) > 0 && !cacheFailed {
		t.update(g, "connecting", "Подключаемся через сохранённый мост…", 0, 0)
		connected, netFailure, msg := t.attempt(ctx, g, cfg, persist, cached, true, func() { saveBridgeCache(persist, time.Now(), cached) }, 40*time.Second)
		if ctx.Err() != nil {
			return
		}
		if connected || !netFailure {
			fail(msg)
			return
		}
		t.rememberCachedFailure(cfg.Region, cached, time.Now())
		cacheFailed = true
	}
	t.update(g, "connecting", "Подключаемся через встроенные мосты…", 0, 0)
	wasReady, networkFailed, msg := t.attempt(ctx, g, cfg, persist, first, false, func() { saveBridgeCache(persist, time.Now(), first) }, 55*time.Second)
	if !mayFallBackFromPreferred(ctx, wasReady, networkFailed) {
		fail(msg)
		return
	}
	t.update(g, "bridge", "Ищем рабочий мост…", 0, 0)
	lines, source, usedRelay, e := t.lookupBridges(ctx, g, false, false)
	if e != nil {
		if ctx.Err() != nil {
			return
		}
		stale := newBridgeCandidates(cachedBridgesFor(persist, time.Now(), 28*24*time.Hour), first)
		if len(cached) == 0 && len(stale) > 0 {
			t.update(g, "connecting", "Пробуем мосты из прошлых подключений…", 0, 0)
			connected, _, _ := t.attempt(ctx, g, cfg, persist, stale, true, func() { saveBridgeCache(persist, time.Now(), stale) }, 45*time.Second)
			if connected || ctx.Err() != nil {
				return
			}
		}
		if errors.Is(e, context.DeadlineExceeded) {
			fail("Сервис Tor не ответил вовремя. Можно добавить мост вручную.", "timeout")
			return
		}
		var f *bridgeFetchError
		if errors.As(e, &f) {
			fail(f.Message, f.Kind)
			return
		}
		fail("Не удалось запросить мост у Tor. Можно добавить официальный мост вручную.", "network")
		return
	}
	tried := append([]string(nil), first...)
	if cacheFailed {
		tried = append(tried, cached...)
	}
	lines = newBridgeCandidates(lines, tried)
	if len(lines) > 0 {
		tried = append(tried, lines...)
		wasReady, canRetry, msg := t.attempt(ctx, g, cfg, persist, lines, source == "settings", func() { saveBridgeCache(persist, time.Now(), lines) }, 48*time.Second)
		if wasReady || !canRetry || ctx.Err() != nil || source != "settings" {
			fail(msg, "bridge-bootstrap")
			return
		}
	} else if source != "settings" {
		fail("Сохранённые мосты не отвечают. Других пока нет.", "bridge-bootstrap")
		return
	}
	// Country settings can contain valid yet temporarily unreachable bridges.
	// The official generic profile may offer a different set; try only once
	// and don't repeat either the cached set or those just tried.
	t.update(g, "bridge", "Запрашиваем общий набор мостов Tor…", 0, 0)
	other, _, _, e := t.lookupBridges(ctx, g, true, usedRelay)
	if ctx.Err() != nil {
		return
	}
	if e != nil {
		var f *bridgeFetchError
		if errors.As(e, &f) && f.Kind != "empty" {
			fail(f.Message, f.Kind)
			return
		}
		fail("Tor не смог подключиться через выданные мосты. Других мостов пока нет.", "bridge-bootstrap")
		return
	}
	other = newBridgeCandidates(other, tried)
	if len(other) == 0 {
		fail("Tor повторно выдал те же недоступные мосты. Других пока нет.", "bridge-bootstrap")
		return
	}
	_, _, msg = t.attempt(ctx, g, cfg, persist, other, false, func() { saveBridgeCache(persist, time.Now(), other) }, 60*time.Second)
	fail(msg, "bridge-bootstrap")
}

func (t *torManager) lookupBridges(ctx context.Context, g uint64, defaultsOnly, preferProxy bool) ([]string, string, bool, error) {
	bridgeCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	source := ""
	selected := func(path string) { source = path }
	usedProxy := false
	proxy := func(requestCtx context.Context) ([]string, error) {
		usedProxy = true
		t.update(g, "bridge", "Пробуем официальный резервный способ получить WebTunnel…", 0, 0)
		return officialMoatViaPT(requestCtx, t.root, findLyrebird(t.engine), defaultsOnly, selected)
	}
	if preferProxy {
		attempt, stop := context.WithTimeout(bridgeCtx, 12*time.Second)
		defer stop()
		lines, e := proxy(attempt)
		return lines, source, usedProxy, e
	}
	lines, e := discoverWebTunnel(bridgeCtx, func(requestCtx context.Context) ([]string, error) {
		return retrieveBridgeCandidates(requestCtx, nil, bridgesBase, defaultsOnly, selected)
	}, proxy)
	return lines, source, usedProxy, e
}

// Convert Tor diagnostics to a fixed vocabulary, never store raw bridge
// addresses, exit fingerprints, PT args or destination hostnames.
type torDiagnosis struct {
	mu      sync.Mutex
	problem string
	wake    chan struct{}
	last    string
}

func (d *torDiagnosis) Write(data []byte) (int, error) {
	text := strings.ToLower(string(data))
	var hint string
	switch {
	case strings.Contains(text, "another tor process"), strings.Contains(text, "already running with the same data directory"):
		hint = "Папка подключения уже занята. Закрой другие копии Flaryo и повтори."
	case strings.Contains(text, "failed to configure"), strings.Contains(text, "failed to parse/validate"):
		hint = "Модуль подключения не принял настройки запуска."
	case strings.Contains(text, "failed to launch managed proxy"), strings.Contains(text, "managed proxy failed"), strings.Contains(text, "unable to launch managed proxy"):
		hint = "Не удалось запустить мост. Проверь установку Flaryo."
	case strings.Contains(text, "clock is"), strings.Contains(text, "clock skew"):
		hint = "Проверь дату, время и часовой пояс Windows."
	}
	d.mu.Lock()
	if hint != "" {
		d.problem = hint
	}
	// Notice text is only a wake-up hint, not proof of a circuit. Keep just
	// the incomplete word suffix to tolerate stdout writes split in the
	// marker; no raw Tor notices are written to disk or returned to the UI.
	const marker = "bootstrapped 100%"
	joint := d.last + text
	if d.wake != nil && strings.Contains(joint, marker) {
		select {
		case d.wake <- struct{}{}:
		default:
		}
	}
	d.last = ""
	for n := len(marker) - 1; n > 0; n-- {
		if strings.HasSuffix(joint, marker[:n]) {
			d.last = marker[:n]
			break
		}
	}
	d.mu.Unlock()
	return len(data), nil
}
func (d *torDiagnosis) or(fallback string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.problem != "" {
		return d.problem
	}
	return fallback
}

func (t *torManager) attempt(ctx context.Context, g uint64, cfg Settings, persist string, lines []string, warm bool, onReady func(), bootstrapBudget ...time.Duration) (wasReady bool, tryOther bool, message string) {
	dir, e := os.MkdirTemp(t.root, "tor-run-")
	if e != nil {
		return false, false, "Не удалось создать папку подключения."
	}
	defer os.RemoveAll(dir)
	conf, control, cookie, e := makeTorConfig(dir, t.engine, cfg.Region, lines, filepath.Join(persist, "network"))
	if e != nil {
		return false, false, "Не удалось подготовить подключение. Проверь установку и настройки моста."
	}
	if ctx.Err() != nil {
		return false, false, ""
	}
	cmd := exec.Command(conf.exe, "-f", conf.file)
	cmd.Dir = filepath.Dir(conf.exe)
	diag := &torDiagnosis{wake: make(chan struct{}, 1)}
	cmd.Stdout = diag
	cmd.Stderr = diag
	transportMemory(cmd)
	prepareChild(cmd)
	if e = cmd.Start(); e != nil {
		return false, false, "Не удалось запустить модуль подключения. Попробуй переустановить Flaryo."
	}
	release := watchChild(cmd)
	defer release()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	var ctrl *torControl
	defer func() {
		// Graceful signal lets Tor flush network-state cache during a normal
		// disconnect. Kill only our own process if it doesn't close promptly.
		if ctrl != nil {
			if ctx.Err() != nil {
				_, _ = ctrl.command("SIGNAL SHUTDOWN")
			}
			_ = ctrl.conn.Close()
		}
		select {
		case <-done:
			return
		default:
		}
		if ctx.Err() != nil {
			timer := time.NewTimer(700 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-done:
				return
			case <-timer.C:
			}
		}
		_ = cmd.Process.Kill()
		<-done
	}()
	t.update(g, "connecting", "Запускаем подключение…", 0, 0)
	started := time.Now()
	lastProgress := started
	highest := -1
	connected := false
	authWasOK := false
	interval := 65 * time.Millisecond
	timer := time.NewTimer(interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return wasReady, false, ""
		case <-done:
			return wasReady, false, diag.or("Соединение прервалось. Попробуй ещё раз.")
		case <-diag.wake:
			if !connected {
				timer.Reset(0)
			}
		case <-timer.C:
			now := time.Now()
			if !connected {
				if !authWasOK && now.Sub(started) > 14*time.Second {
					return wasReady, false, diag.or("Модуль запустился, но не отвечает. Проверь, не блокирует ли его защита Windows.")
				}
				stall, total := 75*time.Second, 190*time.Second
				if warm {
					stall, total = 42*time.Second, 125*time.Second
				}
				if wasReady {
					stall, total = 35*time.Second, 65*time.Second
				} else if len(bootstrapBudget) > 0 && bootstrapBudget[0] > 0 {
					total = min(total, bootstrapBudget[0])
				}
				if now.Sub(lastProgress) > stall || now.Sub(started) > total {
					if hint := diag.or(""); hint != "" {
						return wasReady, false, hint
					}
					return wasReady, true, "Не удалось построить маршрут. Возможно, мост недоступен в этой сети."
				}
			}
			interval = 450 * time.Millisecond
			if ctrl == nil {
				ctrl, _ = openControl(control, cookie)
				if !authWasOK && now.Sub(started) < 2*time.Second {
					interval = 100 * time.Millisecond
				}
			}
			if ctrl != nil {
				p, port, err := ctrl.state()
				if err != nil {
					_ = ctrl.conn.Close()
					ctrl = nil
					if connected {
						t.update(g, "connecting", "Восстанавливаем соединение…", 0, 0)
						connected = false
						started = now
						lastProgress = now
						highest = -1
					}
				} else {
					authWasOK = true
					if p == 100 && port > 0 {
						if !connected {
							if !t.update(g, "ready", "Подключено.", 100, port) {
								return wasReady, false, ""
							}
							connected = true
							if !wasReady && onReady != nil {
								onReady()
							}
							wasReady = true
						}
						interval = 1500 * time.Millisecond
					} else {
						if connected {
							connected = false
							started = now
							lastProgress = now
							highest = -1
						}
						if p > highest {
							highest = p
							lastProgress = now
						}
						t.update(g, "connecting", bootstrapText(p), p, 0)
						interval = 700 * time.Millisecond
					}
				}
			}
			timer.Reset(interval)
		}
	}
}
func bootstrapText(p int) string {
	switch {
	case p < 15:
		return "Подключаемся к мосту…"
	case p < 75:
		return "Получаем данные о маршруте…"
	default:
		return "Строим маршрут…"
	}
}

type torPaths struct{ exe, file string }

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}
func findEngine(root string) string {
	for _, d := range []string{filepath.Join(root, "tor-runtime"), root} {
		for _, x := range []string{filepath.Join(d, "tor", "tor"+exeSuffix()), filepath.Join(d, "tor"+exeSuffix())} {
			if f, e := os.Stat(x); e == nil && f.Mode().IsRegular() && findLyrebird(x) != "" {
				return x
			}
		}
	}
	return ""
}
func findLyrebird(t string) string {
	for _, p := range []string{filepath.Join(filepath.Dir(t), "pluggable_transports", "lyrebird"+exeSuffix()), filepath.Join(filepath.Dir(filepath.Dir(t)), "pluggable_transports", "lyrebird"+exeSuffix()), filepath.Join(filepath.Dir(t), "lyrebird"+exeSuffix())} {
		if f, e := os.Stat(p); e == nil && f.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
func quoted(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(filepath.ToSlash(s)) + `"`
}
func makeTorConfig(dir, engine, region string, lines []string, savedData ...string) (torPaths, string, string, error) {
	exe, e := filepath.Abs(engine)
	if e != nil {
		return torPaths{}, "", "", e
	}
	lyre := findLyrebird(exe)
	if lyre == "" {
		return torPaths{}, "", "", errors.New("missing lyrebird")
	}
	control := filepath.Join(dir, "control.txt")
	cookie := filepath.Join(dir, "control.cookie")
	torrc := filepath.Join(dir, "torrc")
	dataDir := filepath.Join(dir, "data")
	if len(savedData) > 0 {
		dataDir = savedData[0]
	}
	if e = os.MkdirAll(dataDir, 0700); e != nil {
		return torPaths{}, "", "", e
	}
	// The Tor option is a command line with its own parser. Using an
	// absolute quoted executable in this option can split at "Program Files".
	// cmd.Dir always points at tor.exe; the relative installed PT path is fixed.
	ptRel, e := filepath.Rel(filepath.Dir(exe), lyre)
	if e != nil || strings.ContainsAny(ptRel, " \t\n\r\"") {
		return torPaths{}, "", "", errors.New("invalid installed PT path")
	}
	// No default fallbacks: Tor may only use the specified WebTunnel bridges.
	cfg := []string{
		"DataDirectory " + quoted(dataDir),
		"ControlPort auto", "ControlPortWriteToFile " + quoted(control),
		"CookieAuthentication 1", "CookieAuthFile " + quoted(cookie),
		"SocksPort auto", "Log notice stdout", "ClientOnly 1", "SafeLogging 1", "ExitRelay 0",
		fmt.Sprintf("__OwningControllerProcess %d", os.Getpid()), "UseBridges 1",
		"ClientTransportPlugin webtunnel exec " + filepath.ToSlash(ptRel),
	}
	for _, db := range []struct{ name, directive string }{{"geoip", "GeoIPFile"}, {"geoip6", "GeoIPv6File"}} {
		f := filepath.Join(filepath.Dir(filepath.Dir(exe)), "data", db.name)
		if st, e := os.Stat(f); e == nil && st.Mode().IsRegular() {
			cfg = append(cfg, db.directive+" "+quoted(f))
		}
	}
	if region != "auto" && countryPattern.MatchString(region) {
		cfg = append(cfg, "ExitNodes {"+region+"}", "StrictNodes 0")
	}
	for _, line := range lines {
		k, e := bridgeLine(line)
		if e == nil {
			cfg = append(cfg, "Bridge "+k)
		}
	}
	if len(cfg) == 0 || !strings.HasPrefix(cfg[len(cfg)-1], "Bridge ") {
		return torPaths{}, "", "", errors.New("no valid WebTunnel bridge")
	}
	e = os.WriteFile(torrc, []byte(strings.Join(cfg, "\n")+"\n"), 0600)
	return torPaths{exe, torrc}, control, cookie, e
}

type torControl struct {
	conn net.Conn
	read *bufio.Reader
}

func openControl(portfile, cookiefile string) (*torControl, error) {
	b, e := os.ReadFile(portfile)
	if e != nil || len(b) > 120 {
		return nil, errors.New("control endpoint not ready")
	}
	c, e := os.ReadFile(cookiefile)
	if e != nil || len(c) != 32 {
		return nil, errors.New("cookie not ready")
	}
	addr := strings.TrimPrefix(strings.TrimSpace(string(b)), "PORT=")
	h, p, e := net.SplitHostPort(addr)
	port, pe := strconv.Atoi(p)
	if e != nil || pe != nil || h != "127.0.0.1" || port < 1024 || port > 65535 {
		return nil, errors.New("invalid control endpoint")
	}
	sock, e := net.DialTimeout("tcp", addr, 900*time.Millisecond)
	if e != nil {
		return nil, e
	}
	out := &torControl{sock, bufio.NewReaderSize(sock, 65536)}
	if _, e = out.command("AUTHENTICATE " + hex.EncodeToString(c)); e != nil {
		sock.Close()
		return nil, e
	}
	return out, nil
}
func (c *torControl) command(cmd string) ([]string, error) {
	_ = c.conn.SetDeadline(time.Now().Add(1100 * time.Millisecond))
	if _, e := io.WriteString(c.conn, cmd+"\r\n"); e != nil {
		return nil, e
	}
	rows := []string{}
	for i := 0; i < 25; i++ {
		line, e := c.read.ReadSlice('\n')
		if e != nil {
			return nil, e
		}
		s := strings.TrimSpace(string(line))
		if !strings.HasPrefix(s, "250") {
			return nil, errors.New("command failed")
		}
		if strings.HasPrefix(s, "250 ") {
			if value := strings.TrimPrefix(s, "250 "); value != "OK" {
				rows = append(rows, value)
			}
			return rows, nil
		}
		if strings.HasPrefix(s, "250-") {
			rows = append(rows, s[4:])
			continue
		}
		return nil, errors.New("unexpected control response")
	}
	return nil, errors.New("excessive response")
}
func (c *torControl) state() (int, int, error) {
	rows, e := c.command("GETINFO status/bootstrap-phase status/circuit-established net/listeners/socks")
	if e != nil {
		return 0, 0, e
	}
	progress, port := 0, 0
	connected := false
	for _, s := range rows {
		if strings.HasPrefix(s, "status/bootstrap-phase=") {
			if m := bootstrapRE.FindStringSubmatch(s); len(m) == 2 {
				progress, _ = strconv.Atoi(m[1])
			}
		}
		if s == "status/circuit-established=1" {
			connected = true
		}
		if strings.HasPrefix(s, `net/listeners/socks="127.0.0.1:`) {
			socks := strings.TrimPrefix(s, `net/listeners/socks="127.0.0.1:`)
			val, _, ok := strings.Cut(socks, `"`)
			if ok {
				port, _ = strconv.Atoi(val)
			}
		}
	}
	if progress != 100 || !connected || port < 1024 || port > 65535 {
		return progress, 0, nil
	}
	return progress, port, nil
}
