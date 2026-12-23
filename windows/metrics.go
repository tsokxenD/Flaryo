package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync"
	"time"
)

const metricsHost = "check.torproject.org"
const metricsMinimumInterval = 40 * time.Second
const metricsTimeout = 5 * time.Second
const metricsLiveAge = 2 * time.Minute
const metricsHistoryAge = 30 * time.Minute
const metricsMethod = "https-response-after-write"
const metricsRegionalBasis = "configured-profile-history"
const metricsCheckPath = "/api/ip"

var errMetricsUnverified = errors.New("official check did not confirm this route as Tor")

type routePing struct {
	MS        int64 `json:"ms"`
	CheckedAt int64 `json:"checkedAt"`
}

type routeMetricSnapshot struct {
	Since         int64                `json:"since"`
	ElapsedMS     int64                `json:"elapsedMs"`
	Ping          *routePing           `json:"ping"`
	Regions       map[string]routePing `json:"regions"`
	Measuring     bool                 `json:"measuring"`
	Method        string               `json:"method"`
	RegionalBasis string               `json:"regionalBasis"`
	ProbeState    string               `json:"probeState"`
	ProbeAfter    int64                `json:"probeAfter"`
}

type routeMetrics struct {
	mu         sync.Mutex
	region     string
	port       int
	since      time.Time
	generation uint64
	pending    uint64
	running    bool
	cancel     context.CancelFunc
	lastProbe  time.Time
	last       *routePing
	probeState string
	history    map[string]routePing
	now        func() time.Time
	measure    func(context.Context, int) (time.Duration, error)
}

func newRouteMetrics() *routeMetrics {
	return &routeMetrics{history: make(map[string]routePing), now: time.Now, measure: measureRouteLatency}
}

func metricRegion(s string) string {
	s = strings.ToLower(s)
	if s == "auto" || (len(s) == 2 && s[0] >= 'a' && s[0] <= 'z' && s[1] >= 'a' && s[1] <= 'z') {
		return s
	}
	return ""
}

// Caller supplies the already verified process-local Tor SOCKS port; connecting
// or stopping are not active. Repeated status ticks do not restart uptime.
func (m *routeMetrics) setConnected(active bool, region string, port int) {
	region = metricRegion(region)
	if !active || port < 1024 || port > 65535 {
		port = 0
		region = ""
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.port == port && m.region == region {
		return
	}
	m.generation++
	if m.cancel != nil {
		m.cancel()
	}
	m.port, m.region = port, region
	m.last = nil
	m.probeState = "idle"
	m.since = time.Time{}
	if port != 0 {
		m.since = m.now()
	}
}

func (m *routeMetrics) snapshot() routeMetricSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	at := m.now()
	millis := at.UnixMilli()
	s := routeMetricSnapshot{Regions: make(map[string]routePing, len(m.history)), Method: metricsMethod, RegionalBasis: metricsRegionalBasis, ProbeState: "offline"}
	for k, v := range m.history {
		if age := millis - v.CheckedAt; age >= 0 && age <= metricsHistoryAge.Milliseconds() {
			s.Regions[k] = v
		} else {
			delete(m.history, k)
		}
	}
	if m.port == 0 {
		return s
	}
	if !m.since.IsZero() {
		s.Since = m.since.UnixMilli()
		// Both Time values retain monotonic readings in production; manual/NTP wall-clock changes do not reset elapsed.
		s.ElapsedMS = max(int64(0), at.Sub(m.since).Milliseconds())
	}
	if after := m.lastProbe.Add(metricsMinimumInterval); !m.lastProbe.IsZero() && after.After(at) {
		s.ProbeAfter = after.UnixMilli()
	}
	s.ProbeState = m.probeState
	if s.ProbeState == "" {
		s.ProbeState = "idle"
	}
	if m.last != nil {
		if age := millis - m.last.CheckedAt; age >= 0 && age <= metricsLiveAge.Milliseconds() {
			p := *m.last
			s.Ping = &p
		} else if s.ProbeState == "ok" {
			s.ProbeState = "stale"
		}
	}
	s.Measuring = m.running && m.pending == m.generation
	if s.Measuring {
		s.ProbeState = "measuring"
	}
	return s
}

// Never queue work or rotate countries for background measurements. Keep a
// global cooldown, even if there was a timeout or the route is reconnected.
func (m *routeMetrics) probe() {
	m.mu.Lock()
	at := m.now()
	if m.port == 0 || m.running || (!m.lastProbe.IsZero() && at.Sub(m.lastProbe) < metricsMinimumInterval) {
		m.mu.Unlock()
		return
	}
	m.lastProbe = at
	ctx, cancel := context.WithTimeout(context.Background(), metricsTimeout)
	m.running, m.pending, m.cancel = true, m.generation, cancel
	gen, port, region := m.generation, m.port, m.region
	m.mu.Unlock()
	go func() {
		d, e := m.measure(ctx, port)
		m.mu.Lock()
		defer m.mu.Unlock()
		defer cancel()
		m.running = false
		m.cancel = nil
		if gen != m.generation || m.port == 0 {
			return
		}
		if e != nil || ctx.Err() != nil || d <= 0 || d > metricsTimeout {
			m.probeState = metricErrorStatus(ctx, e)
			return
		}
		m.probeState = "ok"
		p := routePing{MS: max(1, d.Milliseconds()), CheckedAt: m.now().UnixMilli()}
		m.last = &p
		if region != "" {
			m.history[region] = p
		}
	}()
}

func metricErrorStatus(ctx context.Context, e error) string {
	var n net.Error
	switch {
	case errors.Is(e, errMetricsUnverified):
		return "unverified"
	case errors.Is(ctx.Err(), context.DeadlineExceeded), errors.Is(e, context.DeadlineExceeded), errors.As(e, &n) && n.Timeout():
		return "timeout"
	default:
		return "unavailable"
	}
}

func measureRouteLatency(ctx context.Context, port int) (time.Duration, error) {
	if port < 1024 || port > 65535 {
		return 0, errors.New("no verified Tor SOCKS port")
	}
	return httpsRouteLatency(ctx, net.JoinHostPort(metricsHost, "443"), func(ctx context.Context, target string) (net.Conn, error) { return viaSOCKS(ctx, port, target) }, nil)
}

// Begin the timer once the request is written after SOCKS/TLS and end it at
// the verified response headers. This is HTTPS response time, NOT ICMP, throughput,
// streaming speed, or a promise for any destination. The tiny official
// JSON response must also confirm a recognized Tor exit before publishing it.
func httpsRouteLatency(ctx context.Context, expected string, dial func(context.Context, string) (net.Conn, error), tlsConfig *tls.Config) (time.Duration, error) {
	t := &http.Transport{
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 16384,
		TLSHandshakeTimeout:    metricsTimeout,
		TLSClientConfig:        tlsConfig, // nil in production: normal platform trust.
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != expected {
				return nil, errors.New("unexpected latency endpoint")
			}
			return dial(ctx, expected)
		},
	}
	defer t.CloseIdleConnections()
	c := &http.Client{Transport: t, Timeout: metricsTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+expected+metricsCheckPath, nil)
	if e != nil {
		return 0, e
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	var writeMu sync.Mutex
	var mark time.Time
	trace := &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
		if info.Err == nil {
			writeMu.Lock()
			mark = time.Now()
			writeMu.Unlock()
		}
	}}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	r, e := c.Do(req)
	if e != nil {
		return 0, e
	}
	defer r.Body.Close()
	writeMu.Lock()
	at := mark
	writeMu.Unlock()
	if at.IsZero() {
		return 0, errors.New("HTTPS timing unavailable")
	}
	d := time.Since(at)
	if r.StatusCode != http.StatusOK {
		return 0, errors.New("latency endpoint unavailable")
	}
	// Ignore the returned IP. Do not record/report an address, IP geolocation,
	// routes, hostnames from the user, or any kind of request history.
	b, e := io.ReadAll(io.LimitReader(r.Body, 2049))
	if e != nil {
		return 0, e
	}
	var proof struct {
		Tor bool `json:"IsTor"`
	}
	if len(b) > 2048 || json.Unmarshal(b, &proof) != nil || !proof.Tor {
		return 0, errMetricsUnverified
	}
	return d, nil
}
