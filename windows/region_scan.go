package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Diagnostic route samples are not the active proxy's ICMP or throughput.
// Each result is HTTPS request-write to first byte on a separately verified exit.
const scanTTL = 10 * time.Minute

var scanCountries = [...]string{"de", "nl", "fi", "ca"}

type scanRow struct {
	Status string `json:"status"`
	MS     int64  `json:"ms,omitempty"`
	At     int64  `json:"at,omitempty"`
	Detail string `json:"detail,omitempty"`
}
type scanView struct {
	Running   bool               `json:"running"`
	Phase     string             `json:"phase"`
	StartedAt int64              `json:"startedAt,omitempty"`
	Rows      map[string]scanRow `json:"rows"`
}
type scanReport func(country string, row scanRow, phase string)
type scanRunner func(context.Context, scanReport) error
type regionScanner struct {
	mu     sync.Mutex
	v      scanView
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

func scanRows(state string) map[string]scanRow {
	r := make(map[string]scanRow, 4)
	for _, cc := range scanCountries {
		r[cc] = scanRow{Status: state}
	}
	return r
}
func (s *regionScanner) snapshot(now time.Time) scanView {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.v
	v.Rows = scanRows("idle")
	for k, row := range s.v.Rows {
		if row.Status == "ok" {
			age := now.UnixMilli() - row.At
			if age < 0 || age >= scanTTL.Milliseconds() {
				row = scanRow{Status: "stale", Detail: "Обновите замер"}
			}
		}
		v.Rows[k] = row
	}
	return v
}
func (s *regionScanner) start(run scanRunner) {
	s.mu.Lock()
	if s.closed || s.done != nil {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	done := make(chan struct{})
	s.cancel = cancel
	s.done = done
	s.v = scanView{Running: true, Phase: "Подготовка отдельного соединения…", StartedAt: time.Now().UnixMilli(), Rows: scanRows("queued")}
	s.mu.Unlock()
	go func() {
		report := func(cc string, row scanRow, phase string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			if phase != "" {
				s.v.Phase = phase
			}
			if _, ok := s.v.Rows[cc]; ok {
				s.v.Rows[cc] = row
			}
		}
		err := run(ctx, report)
		s.mu.Lock()
		terminal := "error"
		detail := "Не удалось завершить проверку."
		switch {
		case errors.Is(ctx.Err(), context.Canceled):
			terminal = "cancelled"
			detail = "Проверка отменена."
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			detail = "Истекло время проверки."
		case err != nil:
			detail = err.Error()
		default:
			s.v.Phase = "Проверка завершена."
		}
		if err != nil || ctx.Err() != nil {
			s.v.Phase = detail
		}
		for cc, row := range s.v.Rows {
			if row.Status == "queued" || row.Status == "running" {
				s.v.Rows[cc] = scanRow{Status: terminal, Detail: detail}
			}
		}
		s.v.Running = false
		s.cancel = nil
		s.done = nil
		close(done)
		s.mu.Unlock()
		cancel()
	}()
}
func (s *regionScanner) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.v.Phase = "Остановка проверки…"
		s.cancel()
	}
}
func (s *regionScanner) close() {
	s.mu.Lock()
	s.closed = true
	ch := s.done
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	if ch != nil {
		<-ch
	}
}

func (a *application) startRegionScan() {
	cfg := a.config()
	t := a.tor
	a.regionScan.start(func(ctx context.Context, report scanReport) error {
		if t == nil || t.engine == "" {
			return errors.New("Не найден сетевой модуль Flaryo.")
		}
		return windowsRegionCheck(ctx, t.engine, t.root, t.persistent, cfg, report)
	})
}

// The private manager has no application callback, system-proxy ownership,
// exposed HTTP relay or shared control/data directory. Reuse bridge selection,
// process/job cleanup and authenticated Tor bootstrap from the primary engine.
func windowsRegionCheck(parent context.Context, engine, runtimeRoot, mainRoot string, cfg Settings, report scanReport) error {
	return runWindowsRegionCheck(parent, engine, runtimeRoot, mainRoot, cfg, report, measureRegionExit)
}

type regionProbe func(context.Context, int, string) (exitSample, error)

func runWindowsRegionCheck(parent context.Context, engine, runtimeRoot, mainRoot string, cfg Settings, report scanReport, probe regionProbe) error {
	// Each lane exclusively owns its Tor process, ExitNodes setting, control
	// and SOCKS sockets, and on-disk state. Never use the active proxy.
	return scanInLanes(parent, report, func(ctx context.Context, lane int, progress func(string), serve scanLaneReady) error {
		return regionLane(ctx, lane, engine, runtimeRoot, mainRoot, cfg, progress, serve, probe)
	})
}

const scanParallelism = 2

type scanLaneReady func(context.Context, func(string) scanRow)
type scanLaneRunner func(context.Context, int, func(string), scanLaneReady) error

func scanInLanes(parent context.Context, report scanReport, run scanLaneRunner) error {
	ctx, stop := context.WithCancel(parent)
	defer stop()
	var mu sync.Mutex
	next, finished := 0, 0
	// One callback at a time, independent of how quickly a lane becomes ready.
	progress := func(msg string) {
		mu.Lock()
		defer mu.Unlock()
		if next == 0 && ctx.Err() == nil {
			report("", scanRow{}, msg)
		}
	}
	serve := func(laneCtx context.Context, measure func(string) scanRow) {
		for {
			mu.Lock()
			if ctx.Err() != nil || laneCtx.Err() != nil || next == len(scanCountries) {
				mu.Unlock()
				return
			}
			cc := scanCountries[next]
			next++
			report(cc, scanRow{Status: "running", Detail: "Проверяем выход и HTTPS-отклик…"}, "Проверяем выбранные регионы…")
			mu.Unlock()
			row := measure(cc)
			mu.Lock()
			if ctx.Err() == nil {
				if laneCtx.Err() != nil {
					row = scanRow{Status: "error", Detail: "Диагностическое соединение завершено."}
				}
				report(cc, row, "")
				finished++
				if finished == len(scanCountries) {
					stop() // Don't wait for a slow second bootstrap.
				}
			}
			mu.Unlock()
		}
	}
	results := make(chan error, scanParallelism)
	for i := 0; i < scanParallelism; i++ {
		go func(lane int) { results <- run(ctx, lane, progress, serve) }(i)
	}
	var failure error
	for i := 0; i < scanParallelism; i++ {
		if err := <-results; err != nil && failure == nil {
			failure = err
		}
	}
	if parent.Err() != nil {
		return parent.Err()
	}
	if finished == len(scanCountries) {
		return nil
	}
	if failure != nil {
		return failure
	}
	return errors.New("Диагностическое соединение завершено.")
}

func regionLane(parent context.Context, lane int, engine, runtimeRoot, mainRoot string, cfg Settings, progress func(string), serve scanLaneReady, probe regionProbe) error {
	tmp, e := os.MkdirTemp(runtimeRoot, "region-check-")
	if e != nil {
		return errors.New("Не удалось создать папку диагностики.")
	}
	defer os.RemoveAll(tmp)
	storage := filepath.Join(mainRoot, "region-check-cache") // lane 0 reuses the existing diagnostic cache.
	if lane != 0 {
		storage = filepath.Join(mainRoot, "region-check-cache-"+strconv.Itoa(lane))
	}
	cached := filepath.Join(storage, "tor-local")
	if e = os.MkdirAll(cached, 0700); e != nil {
		return errors.New("Нет доступа к кэшу диагностики.")
	}
	// Seed only missing diagnostic bridge metadata, never share a running Tor DataDirectory.
	if cfg.Bridge == "" && len(cachedBridges(cached, time.Now())) == 0 {
		saveBridgeCache(cached, time.Now(), cachedBridges(filepath.Join(mainRoot, "tor-local"), time.Now()))
	}
	private := newTor(tmp, engine, newRelay(), storage)
	cfg.Region = "auto"
	cfg.ProfileID = ""
	ctx, stop := context.WithCancel(parent)
	done := make(chan struct{})
	go func() { defer close(done); private.run(ctx, 0, cfg) }()
	defer func() { stop(); <-done }()
	ticker := time.NewTicker(160 * time.Millisecond)
	defer ticker.Stop()
	budget := time.NewTimer(110 * time.Second)
	defer budget.Stop()
	var ctrl *torControl
	var port int
	for ctrl == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return regionBootstrapFailure(private.snapshot())
		case <-budget.C:
			return errors.New("Мост не установил отдельное соединение вовремя.")
		case <-ticker.C:
		}
		state := private.snapshot()
		if state.State == "bridge" || state.State == "connecting" {
			p := state.Message
			if state.Progress > 0 {
				p = fmt.Sprintf("Подготовка маршрута: %d%%", state.Progress)
			}
			progress(p)
		}
		if state.State != "ready" {
			continue
		}
		// Only this isolated manager creates directories here; no user Tor control port is ever opened.
		files, _ := filepath.Glob(filepath.Join(tmp, "tor-run-*", "control.txt"))
		for _, f := range files {
			c, err := openControl(f, filepath.Join(filepath.Dir(f), "control.cookie"))
			if err != nil {
				continue
			}
			p, listen, err := c.state()
			if err == nil && p == 100 && listen > 0 {
				ctrl, port = c, listen
				break
			}
			_ = c.conn.Close()
		}
	}
	defer ctrl.conn.Close()
	// Stop accepting further work promptly when the private process disappears.
	go func() {
		select {
		case <-done:
			stop()
		case <-ctx.Done():
		}
	}()
	serve(ctx, func(cc string) scanRow {
		if _, err := ctrl.command("SETCONF ExitNodes={" + cc + "}"); err != nil {
			return scanRow{Status: "error", Detail: "Не удалось выбрать выходной регион."}
		}
		limit, cancel := context.WithTimeout(ctx, 26*time.Second)
		defer cancel()
		msg := "Нет ответа через выбранный регион."
		for attempt := 0; attempt < 2 && limit.Err() == nil; attempt++ {
			identity, err := digestToken()
			if err != nil {
				break
			}
			each, end := context.WithTimeout(limit, 13*time.Second)
			r, err := probe(each, port, identity)
			end()
			if err != nil {
				if errors.Is(err, errMetricsUnverified) {
					msg = "Ответ не подтвердил выход Tor."
				}
				continue
			}
			// Only a parsed IP address can reach the control protocol. Never return or log it.
			if !exitMatches(ctrl, r.ip, cc) {
				msg = "Страна выхода не подтверждена."
				continue
			}
			if limit.Err() != nil {
				break
			}
			return scanRow{Status: "ok", MS: max(int64(1), r.elapsed.Milliseconds()), At: time.Now().UnixMilli()}
		}
		return scanRow{Status: "error", Detail: msg}
	})

	return nil
}
func regionBootstrapFailure(s TorState) error {
	if s.State == "failed" && s.Message != "" {
		return errors.New(s.Message)
	}
	return errors.New("Модуль диагностики остановлен до подключения.")
}

type scanCommander interface {
	command(string) ([]string, error)
}

func exitMatches(c scanCommander, ip netip.Addr, cc string) bool {
	if !ip.IsValid() || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	key := "ip-to-country/" + ip.Unmap().String()
	v, e := c.command("GETINFO " + key)
	return e == nil && len(v) == 1 && strings.EqualFold(v[0], key+"="+cc)
}

type exitSample struct {
	elapsed time.Duration
	ip      netip.Addr
}

func measureRegionExit(ctx context.Context, port int, identity string) (exitSample, error) {
	if port < 1024 || port > 65535 || identity == "" {
		return exitSample{}, errMetricsUnverified
	}
	// SOCKS5h resolves the fixed destination on the exit side. Unique auth isolates
	// each sample (Tor's default IsolateSOCKSAuth), even after changing ExitNodes.
	proxy := &url.URL{Scheme: "socks5h", Host: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), User: url.UserPassword(identity, "diag")}
	t := &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16384, TLSHandshakeTimeout: 10 * time.Second}
	defer t.CloseIdleConnections()
	c := &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return readExitSample(ctx, c, "https://"+metricsHost+metricsCheckPath)
}
func readExitSample(ctx context.Context, c *http.Client, endpoint string) (exitSample, error) {
	q, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return exitSample{}, e
	}
	q.Header.Set("Cache-Control", "no-store")
	q.Header.Set("Accept", "application/json")
	var mu sync.Mutex
	var start, finish time.Time
	trace := &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
		if info.Err == nil {
			mu.Lock()
			start = time.Now()
			mu.Unlock()
		}
	}, GotFirstResponseByte: func() { mu.Lock(); finish = time.Now(); mu.Unlock() }}
	r, e := c.Do(q.WithContext(httptrace.WithClientTrace(ctx, trace)))
	if e != nil {
		return exitSample{}, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return exitSample{}, errors.New("endpoint unavailable")
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 2049))
	if e != nil {
		return exitSample{}, e
	}
	var v struct {
		Tor bool   `json:"IsTor"`
		IP  string `json:"IP"`
	}
	if len(b) > 2048 || json.Unmarshal(b, &v) != nil || !v.Tor {
		return exitSample{}, errMetricsUnverified
	}
	ip, e := netip.ParseAddr(v.IP)
	if e != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return exitSample{}, errMetricsUnverified
	}
	mu.Lock()
	defer mu.Unlock()
	if start.IsZero() || !finish.After(start) {
		return exitSample{}, errors.New("HTTPS timing unavailable")
	}
	return exitSample{finish.Sub(start), ip}, nil
}
