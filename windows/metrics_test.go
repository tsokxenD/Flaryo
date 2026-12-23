package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func waitProbe(t *testing.T, m *routeMetrics) {
	t.Helper()
	until := time.Now().Add(time.Second)
	for {
		m.mu.Lock()
		done := !m.running
		m.mu.Unlock()
		if done {
			return
		}
		if time.Now().After(until) {
			t.Fatal("probe did not finish")
		}
		time.Sleep(time.Millisecond)
	}
}
func TestRouteMetricsActiveCooldownAndHistory(t *testing.T) {
	m := newRouteMetrics()
	at := time.Unix(1000, 0)
	m.now = func() time.Time { return at }
	var calls atomic.Int32
	m.measure = func(_ context.Context, port int) (time.Duration, error) {
		calls.Add(1)
		return time.Duration(port-1024) * time.Millisecond, nil
	}
	m.probe()
	if calls.Load() != 0 || m.snapshot().Since != 0 {
		t.Fatal("offline probe must not run")
	}
	m.setConnected(true, "DE", 1424)
	m.probe()
	m.probe()
	waitProbe(t, m)
	s := m.snapshot()
	if s.Since != at.UnixMilli() || s.Ping == nil || s.Ping.MS != 400 || s.Regions["de"].MS != 400 || s.Measuring || calls.Load() != 1 {
		t.Fatalf("first sample: %+v", s)
	}
	at = at.Add(10 * time.Second)
	m.setConnected(true, "de", 1424)
	m.probe()
	if snap := m.snapshot(); snap.Since == at.UnixMilli() || snap.ElapsedMS != 10000 {
		t.Fatal("status tick reset uptime")
	}
	m.setConnected(true, "FR", 1224)
	m.probe()
	if s = m.snapshot(); s.Ping != nil || s.Measuring || len(s.Regions) != 1 || s.Since != at.UnixMilli() || calls.Load() != 1 {
		t.Fatalf("route/change cooldown: %+v", s)
	}
	at = at.Add(31 * time.Second)
	m.probe()
	waitProbe(t, m)
	s = m.snapshot()
	if s.Ping == nil || s.Ping.MS != 200 || s.Regions["fr"].MS != 200 || len(s.Regions) != 2 || calls.Load() != 2 {
		t.Fatalf("new route sample: %+v", s)
	}
	delete(s.Regions, "de")
	s.Ping.MS = 1
	s = m.snapshot()
	if len(s.Regions) != 2 || s.Ping.MS != 200 {
		t.Fatal("snapshots must be independent")
	}
	m.setConnected(false, "fr", 1224)
	s = m.snapshot()
	if s.Since != 0 || s.ElapsedMS != 0 || s.Ping != nil || len(s.Regions) != 2 {
		t.Fatalf("offline snapshot: %+v", s)
	}
}

func TestRouteMetricsIgnoresSupersededResponse(t *testing.T) {
	m := newRouteMetrics()
	started, cancelled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	m.measure = func(ctx context.Context, _ int) (time.Duration, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		<-release
		return 12 * time.Millisecond, nil
	}
	m.setConnected(true, "de", 9050)
	m.probe()
	<-started
	if !m.snapshot().Measuring {
		t.Fatal("active measurement not shown")
	}
	m.setConnected(true, "ca", 9051)
	<-cancelled
	if m.snapshot().Measuring {
		t.Fatal("stale measurement shown")
	}
	m.probe()
	close(release)
	waitProbe(t, m)
	s := m.snapshot()
	if s.Ping != nil || len(s.Regions) != 0 || s.Measuring {
		t.Fatalf("old result leaked into changed route: %+v", s)
	}
}

func TestRouteMetricStatusesAndExpiry(t *testing.T) {
	m := newRouteMetrics()
	at := time.Unix(1700000000, 0)
	m.now = func() time.Time { return at }
	state := m.snapshot()
	if state.ProbeState != "offline" || state.Method != "https-response-after-write" || state.RegionalBasis != "configured-profile-history" {
		t.Fatal(state)
	}
	m.setConnected(true, "de", 9050)
	if s := m.snapshot(); s.ProbeState != "idle" || s.ProbeAfter != 0 {
		t.Fatal(s)
	}
	m.measure = func(context.Context, int) (time.Duration, error) { return 5 * time.Millisecond, nil }
	m.probe()
	waitProbe(t, m)
	if s := m.snapshot(); s.ProbeState != "ok" || s.Ping == nil || s.ProbeAfter != at.Add(metricsMinimumInterval).UnixMilli() {
		t.Fatal(s)
	}
	at = at.Add(metricsLiveAge + time.Second)
	if s := m.snapshot(); s.Ping != nil || s.ProbeState != "stale" || s.Regions["de"].MS != 5 || s.ProbeAfter != 0 {
		t.Fatal(s)
	}
	m.measure = func(context.Context, int) (time.Duration, error) { return 0, errMetricsUnverified }
	m.probe()
	waitProbe(t, m)
	if s := m.snapshot(); s.Ping != nil || s.ProbeState != "unverified" {
		t.Fatal(s)
	}
	at = at.Add(metricsHistoryAge)
	if s := m.snapshot(); len(s.Regions) != 0 {
		t.Fatal("old profile history displayed")
	}
	m.measure = func(context.Context, int) (time.Duration, error) { return 0, context.DeadlineExceeded }
	m.probe()
	waitProbe(t, m)
	if s := m.snapshot(); s.Ping != nil || s.ProbeState != "timeout" {
		t.Fatal(s)
	}
}

func TestRouteHTTPSOnlyCountsVerifiedTorResponse(t *testing.T) {
	for _, tc := range []struct {
		name           string
		status         int
		body           string
		ok, unverified bool
	}{
		{"verified", 200, `{"IsTor":true,"IP":"87.0.0.1"}`, true, false},
		{"no proof", 200, `{"IsTor":false,"IP":"87.0.0.1"}`, false, true},
		{"missing proof", 200, `{"IP":"87.0.0.1"}`, false, true},
		{"malformed", 200, `{"IsTor":true}false`, false, true},
		{"large", 200, `{"IsTor":true,"untrusted":"` + strings.Repeat("x", 3000) + `"}`, false, true},
		{"denied", 403, `{"IsTor":true}`, false, false},
		{"redirect", 302, `{"IsTor":true}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != metricsCheckPath || r.Method != http.MethodGet || r.Header.Get("Cache-Control") != "no-store" {
					t.Errorf("unexpected outbound request (%s %s)", r.Method, r.URL.Path)
				}
				w.Header().Set("Location", "/must-not-follow")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			authority := srv.Listener.Addr().String()
			var count atomic.Int32
			d, e := httpsRouteLatency(context.Background(), authority, func(ctx context.Context, target string) (net.Conn, error) {
				count.Add(1)
				if target != authority {
					t.Error("unapproved destination")
					return nil, errors.New("unapproved destination")
				}
				dialer := net.Dialer{}
				return dialer.DialContext(ctx, "tcp", target)
			}, srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone())
			if (e == nil) != tc.ok || (d > 0) != tc.ok || errors.Is(e, errMetricsUnverified) != tc.unverified || count.Load() != 1 {
				t.Fatalf("duration=%v err=%v dials=%d", d, e, count.Load())
			}
		})
	}
}

func TestProfileLatencyExcludesConnectionSetup(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"IsTor":true}`)
	}))
	defer srv.Close()
	addr := srv.Listener.Addr().String()
	start := time.Now()
	got, e := httpsRouteLatency(context.Background(), addr, func(ctx context.Context, _ string) (net.Conn, error) {
		time.Sleep(230 * time.Millisecond)
		return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}, srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone())
	if e != nil || got <= 0 || time.Since(start)-got < 215*time.Millisecond {
		t.Fatalf("setup time counted as response time: measured=%v total=%v error=%v", got, time.Since(start), e)
	}
}
