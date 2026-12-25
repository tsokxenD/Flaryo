package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Set to the verified canonical public GitHub repository when the public build is prepared.
// Never load an update origin, asset URL or arbitrary open command from user settings.
const updateRepository = "tsokxenD/Flaryo"
const legacyUpdateRepository = "tsokxenD/Emberlane"

// A rename preserves this verified numeric GitHub repository ID. A fork using its
// own repository must set its own immutable ID or use the conventional endpoint.
const officialUpdateID = "1508371923"

func latestEndpoint(repo string) string {
	if repo == updateRepository || repo == legacyUpdateRepository {
		return "https://api.github.com/repositories/" + officialUpdateID + "/releases/latest"
	}
	return "https://api.github.com/repos/" + repo + "/releases/latest"
}
func updateAliases(repo string) []string {
	if repo == updateRepository || repo == legacyUpdateRepository {
		return []string{updateRepository, legacyUpdateRepository}
	}
	return []string{repo}
}

func windowsReleaseAsset(tag string) string {
	return "Flaryo-" + strings.TrimPrefix(tag, "v") + "-Windows-Setup.zip"
}

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
var stableReleasePattern = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})([a-z]?)$`)

type publicRelease struct {
	etag        string
	notModified bool
	Tag         string `json:"tag_name"`
	Draft       bool   `json:"draft"`
	Pre         bool   `json:"prerelease"`
	Assets      []struct {
		Name   string `json:"name"`
		State  string `json:"state"`
		Size   int64  `json:"size"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}
type updateStatus struct {
	State       string `json:"state"`
	Latest      string `json:"latest,omitempty"`
	URL         string `json:"url,omitempty"`
	Asset       string `json:"asset,omitempty"`
	CheckedAt   int64  `json:"checkedAt,omitempty"`
	Reason      string `json:"reason,omitempty"`
	RetryAt     int64  `json:"retryAt,omitempty"`
	Installable bool   `json:"installable,omitempty"`
}
type updateSaved struct {
	ETag         string `json:"etag,omitempty"`
	Failures     int    `json:"failures,omitempty"`
	SourceRepo   string `json:"sourceRepo,omitempty"`
	BinaryDigest string `json:"binaryDigest,omitempty"`
	AssetName    string `json:"assetName,omitempty"`
	Repo         string `json:"repo"`
	At           int64  `json:"checkedAt"`
	Tag          string `json:"tag,omitempty"`
	Failure      string `json:"failure,omitempty"`
	RetryAt      int64  `json:"retryAt,omitempty"`
}
type releaseFetch func(context.Context, string) (publicRelease, error)
type releaseChecker struct {
	mu                sync.Mutex
	wg                sync.WaitGroup
	root, repo, local string
	fetch             releaseFetch
	launch            func(string) error
	ctx               context.Context
	stop              context.CancelFunc
	cancel            context.CancelFunc
	state             string
	entry             updateSaved
	closed            bool
	now               func() time.Time
}

func newerRelease(a, b string) bool {
	x, y := stableReleasePattern.FindStringSubmatch(a), stableReleasePattern.FindStringSubmatch(b)
	if x == nil || y == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return x[4] > y[4]
}
func (c *releaseChecker) safeURL(tag string) (string, string) {
	if !repositoryPattern.MatchString(c.repo) || !stableReleasePattern.MatchString(tag) || !strings.HasPrefix(tag, "v") {
		return "", ""
	}
	repo, name := c.repo, windowsReleaseAsset(tag)
	if c.entry.SourceRepo != "" && c.entry.AssetName != "" {
		for _, allowed := range updateAliases(c.repo) {
			if c.entry.SourceRepo == allowed && (c.entry.AssetName == name || c.entry.AssetName == "Emberlane-"+strings.TrimPrefix(tag, "v")+"-Windows-Setup.zip") {
				repo, name = allowed, c.entry.AssetName
				break
			}
		}
	}
	b := "https://github.com/" + repo + "/releases/"
	return b + "tag/" + tag, b + "download/" + tag + "/" + name
}
func newReleaseChecker(root, repo, local string, f releaseFetch, launch func(string) error) *releaseChecker {
	ctx, stop := context.WithCancel(context.Background())
	c := &releaseChecker{root: root, repo: repo, local: local, fetch: f, launch: launch, ctx: ctx, stop: stop, state: "idle", now: time.Now}
	if data, e := os.ReadFile(filepath.Join(root, "public-updates.json")); e == nil && len(data) < 2048 {
		var r updateSaved
		if json.Unmarshal(data, &r) == nil && (r.Repo == repo || repo == updateRepository && r.Repo == legacyUpdateRepository) && r.At > 0 && r.At <= time.Now().Unix()+300 {
			if !validReleaseETag(r.ETag) {
				r.ETag = ""
			}
			if r.Failures < 0 || r.Failures > 8 {
				r.Failures = 0
			}
			c.entry = r
			if r.Failure != "" {
				c.state = "error"
			} else if u, _ := c.safeURL(r.Tag); u != "" {
				if newerRelease(r.Tag, local) {
					c.state = "available"
				} else {
					c.state = "current"
				}
			}
		}
	}
	return c
}
func (c *releaseChecker) snapshot() updateStatus {
	if !repositoryPattern.MatchString(c.repo) {
		return updateStatus{State: "unavailable"}
	}
	v := updateStatus{State: c.state, CheckedAt: c.entry.At, Reason: c.entry.Failure, RetryAt: c.entry.RetryAt}
	if u, asset := c.safeURL(c.entry.Tag); u != "" {
		v.Latest = strings.TrimPrefix(c.entry.Tag, "v")
		v.Installable = c.entry.BinaryDigest != ""
		if newerRelease(c.entry.Tag, c.local) {
			v.URL = u
			v.Asset = asset
		}
	}
	return v
}
func (c *releaseChecker) view() updateStatus {
	if c == nil {
		return updateStatus{State: "idle"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot()
}
func (c *releaseChecker) open() error {
	if c != nil {
		c.mu.Lock()
		v := c.snapshot()
		c.mu.Unlock()
		if v.State == "available" && v.URL != "" && c.launch != nil {
			return c.launch(v.URL)
		}
	}
	return errors.New("Подтверждённого обновления пока нет.")
}
func (c *releaseChecker) start(manual bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed || c.cancel != nil || c.fetch == nil || !repositoryPattern.MatchString(c.repo) {
		return
	}
	now := c.now()
	age := now.Sub(time.Unix(c.entry.At, 0))
	// Manual checks are immediate when no request is in flight, except a
	// mandatory GitHub retry window. Background failures use backoff; normal
	// checks share one persisted four-minute minimum interval.
	if c.entry.RetryAt > now.Unix() && (!manual || c.entry.Failure == "rate_limit") {
		return
	}
	if !manual && c.entry.At != 0 && c.entry.RetryAt == 0 && age < releaseAutoInterval {
		return
	}
	prior := c.entry
	conditional := ""
	if prior.Failure == "" && validReleaseETag(prior.ETag) {
		if u, _ := c.safeURL(prior.Tag); u != "" {
			conditional = prior.ETag
		}
	}
	c.entry = updateSaved{Repo: c.repo, Tag: prior.Tag, At: now.Unix(), Failure: "interrupted", Failures: prior.Failures}
	// Do not blink the already visible, validated update banner during routine
	// revalidation. Manual checks retain the existing "Проверяем…" UI.
	if !manual && c.state == "available" && conditional != "" {
		c.entry.SourceRepo, c.entry.AssetName, c.entry.BinaryDigest = prior.SourceRepo, prior.AssetName, prior.BinaryDigest
	} else {
		c.state = "checking"
	}
	c.saveLocked()
	ctx, cancel := context.WithTimeout(c.ctx, releaseProxyBudget)
	c.cancel = cancel
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer cancel()
		r, e := c.fetch(context.WithValue(ctx, releaseETagKey{}, conditional), latestEndpoint(c.repo))
		c.mu.Lock()
		defer c.mu.Unlock()
		c.cancel = nil
		if c.closed {
			return
		}
		c.state = "error"
		if e == nil {
			e = ctx.Err()
		}
		if e == nil && r.notModified {
			// A 304 is usable only for the same previously validated feed. Never
			// infer asset digests or a version from an empty response.
			if conditional == "" || r.etag != conditional {
				e = &releaseProblem{kind: "metadata"}
			} else {
				c.entry = prior
				c.entry.Repo, c.entry.At, c.entry.Failure, c.entry.RetryAt, c.entry.Failures = c.repo, c.now().Unix(), "", 0, 0
				if newerRelease(prior.Tag, c.local) {
					c.state = "available"
				} else {
					c.state = "current"
				}
				c.saveLocked()
				return
			}
		}
		if e != nil {
			f := releaseFailure(e)
			c.entry.Failure = f.kind
			c.entry.RetryAt = f.until
		} else {
			c.entry.Failure = "metadata"
		}
		ok := false
		if stableReleasePattern.MatchString(r.Tag) && strings.HasPrefix(r.Tag, "v") {
			for _, repo := range updateAliases(c.repo) {
				for _, name := range []string{windowsReleaseAsset(r.Tag), "Emberlane-" + strings.TrimPrefix(r.Tag, "v") + "-Windows-Setup.zip"} {
					url := "https://github.com/" + repo + "/releases/download/" + r.Tag + "/" + name
					for _, a := range r.Assets {
						if a.Name == name && a.State == "uploaded" && a.Size > 0 && a.URL == url {
							if e == nil && !r.Draft && !r.Pre {
								c.entry.SourceRepo = repo
								c.entry.AssetName = name
							}
							ok = true
							break
						}
					}
					if ok {
						break
					}
				}
				if ok {
					break
				}
			}
		}
		if e == nil && ctx.Err() == nil && !r.Draft && !r.Pre && ok {
			c.entry.Tag = r.Tag
			c.entry.BinaryDigest = ""
			if asset, ok := verifiedBinaryAsset(r, r.Tag); ok {
				c.entry.BinaryDigest = asset.Digest
			}
			c.entry.Failure = ""
			c.entry.ETag = r.etag
			c.entry.Failures, c.entry.RetryAt = 0, 0
			if newerRelease(r.Tag, c.local) {
				c.state = "available"
			} else {
				c.state = "current"
			}
		}
		// Track bounded retry delays on all failures. A mandatory GitHub
		// Retry-After / rate-limit reset is never shortened by local backoff.
		if c.entry.Failure != "" {
			c.entry.Failures = min(prior.Failures+1, 8)
			retry := c.now().Add(releaseBackoff(c.entry.Failure, c.entry.Failures)).Unix()
			if c.entry.RetryAt < retry {
				c.entry.RetryAt = retry
			}
			c.entry.ETag = ""
		}
		c.saveLocked()
	}()
}
func (c *releaseChecker) saveLocked() {
	if c.root == "" {
		return
	}
	b, e := json.Marshal(c.entry)
	if e != nil {
		return
	}
	f, e := os.CreateTemp(c.root, "release-check-")
	if e != nil {
		return
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, e = f.Write(b)
	ce := f.Close()
	if e == nil && ce == nil {
		_ = atomicSettingsReplace(tmp, filepath.Join(c.root, "public-updates.json"))
	}
}
func (c *releaseChecker) stopRequest() {
	if c != nil {
		c.mu.Lock()
		if c.cancel != nil {
			c.cancel()
		}
		c.mu.Unlock()
	}
}
func (c *releaseChecker) close() {
	if c != nil {
		c.mu.Lock()
		c.closed = true
		c.stop()
		c.mu.Unlock()
		c.wg.Wait()
	}
}
func (a *application) fetchRelease(ctx context.Context, endpoint string) (publicRelease, error) {
	if endpoint != latestEndpoint(updateRepository) || !repositoryPattern.MatchString(updateRepository) {
		return publicRelease{}, errors.New("нет публичного репозитория")
	}
	a.conn.Lock()
	active := a.ownership.owns()
	want := a.desired.Load()
	using := a.tor.inUse()
	a.conn.Unlock()
	if !active && (want || using) {
		return publicRelease{}, &releaseProblem{kind: "route_changed"}
	}
	return a.fetchReleaseMode(ctx, endpoint, active)
}

const releaseProxyBudget = 35 * time.Second

type releaseProblem struct {
	kind  string
	until int64
}

func (e *releaseProblem) Error() string { return e.kind }
func releaseFailure(e error) *releaseProblem {
	var f *releaseProblem
	if errors.As(e, &f) {
		return f
	}
	if errors.Is(e, context.Canceled) {
		return &releaseProblem{kind: "interrupted"}
	}
	var timeout net.Error
	if errors.Is(e, context.DeadlineExceeded) || errors.As(e, &timeout) && timeout.Timeout() {
		return &releaseProblem{kind: "timeout"}
	}
	var verify *tls.CertificateVerificationError
	var ca x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var host x509.HostnameError
	if errors.As(e, &verify) || errors.As(e, &ca) || errors.As(e, &invalid) || errors.As(e, &host) {
		return &releaseProblem{kind: "tls"}
	}
	return &releaseProblem{kind: "network"}
}
func (a *application) fetchReleaseMode(ctx context.Context, endpoint string, active bool) (publicRelease, error) {
	budget := 10 * time.Second
	if active {
		budget = releaseProxyBudget
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 16384, TLSHandshakeTimeout: 4 * time.Second, ResponseHeaderTimeout: 6 * time.Second}
	// No absolute proxy URLs, ambient HTTP proxies or user routing rules on this path.
	// Only the active engine resolves the fixed public name. No direct fallback.
	if active {
		tr.TLSHandshakeTimeout = 12 * time.Second
		tr.ResponseHeaderTimeout = 15 * time.Second
		port := a.readyUpdatePort()
		if port == 0 {
			return publicRelease{}, &releaseProblem{kind: "route_changed"}
		}
		tr.DialContext = func(_ context.Context, n, addr string) (net.Conn, error) {
			if n != "tcp" || addr != "api.github.com:443" || ctx.Err() != nil || a.readyUpdatePort() != port {
				return nil, &releaseProblem{kind: "route_changed"}
			}
			conn, e := a.tor.dialTransport(ctx, port, addr)
			if ctx.Err() != nil {
				if conn != nil {
					conn.Close()
				}
				return nil, ctx.Err()
			}
			if e != nil {
				if f := releaseFailure(e); f.kind == "timeout" {
					return nil, f
				}
				return nil, &releaseProblem{kind: "relay"}
			}
			if a.readyUpdatePort() != port {
				conn.Close()
				return nil, &releaseProblem{kind: "route_changed"}
			}
			return conn, nil
		}
	} else {
		dial := &net.Dialer{Timeout: 5 * time.Second}
		tr.DialContext = func(ctx context.Context, n, addr string) (net.Conn, error) {
			if addr != "api.github.com:443" || a.desired.Load() || a.ownership.owns() {
				return nil, &releaseProblem{kind: "route_changed"}
			}
			return dial.DialContext(ctx, n, addr)
		}
	}
	defer tr.CloseIdleConnections()
	r, e := githubLatest(ctx, endpoint, tr)
	if ctx.Err() != nil {
		return publicRelease{}, ctx.Err()
	}
	return r, e
}
func (a *application) readyUpdatePort() int {
	if a.router == nil || !a.ownership.owns() || a.tor.snapshot().State != "ready" {
		return 0
	}
	a.router.mu.Lock()
	defer a.router.mu.Unlock()
	return a.router.port
}

type releaseETagKey struct{}

func validReleaseETag(s string) bool {
	if len(s) < 2 || len(s) > 512 {
		return false
	}
	v := strings.TrimPrefix(s, "W/")
	if len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' {
		return false
	}
	for _, ch := range []byte(v[1 : len(v)-1]) {
		if ch < 0x21 || ch == 0x22 || ch > 0x7e {
			return false
		}
	}
	return true
}

func githubLatest(ctx context.Context, endpoint string, tr http.RoundTripper) (publicRelease, error) {
	var r publicRelease
	c := http.Client{Transport: tr, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return r, e
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "Flaryo-Windows/"+version)
	etag, _ := ctx.Value(releaseETagKey{}).(string)
	if validReleaseETag(etag) {
		req.Header.Set("If-None-Match", etag)
	}
	resp, e := c.Do(req)
	if e != nil {
		return r, e
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		if req.Header.Get("If-None-Match") == "" {
			return r, &releaseProblem{kind: "metadata"}
		}
		r.notModified, r.etag = true, etag
		return r, nil
	}
	if resp.StatusCode != 200 {
		limited := resp.StatusCode == 429
		if resp.StatusCode == 403 {
			// Ordinary 403s aren't proof of a shared-exit rate limit.
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			var msg struct{ Message string }
			_ = json.Unmarshal(b, &msg)
			limited = resp.Header.Get("X-RateLimit-Remaining") == "0" || resp.Header.Get("Retry-After") != "" || strings.Contains(strings.ToLower(msg.Message), "rate limit")
			if !limited {
				return r, &releaseProblem{kind: "denied"}
			}
		}
		if limited {
			now := time.Now()
			retry := now.Add(time.Minute)
			if n, e := strconv.ParseInt(resp.Header.Get("X-RateLimit-Reset"), 10, 64); e == nil && resp.Header.Get("X-RateLimit-Remaining") == "0" && n > retry.Unix() {
				retry = time.Unix(n, 0)
			}
			raw := resp.Header.Get("Retry-After")
			if n, e := strconv.Atoi(raw); e == nil && n >= 0 && n <= 86400 {
				if after := now.Add(time.Duration(n) * time.Second); after.After(retry) {
					retry = after
				}
			} else if after, e := http.ParseTime(raw); e == nil && after.After(retry) {
				retry = after
			}
			if limit := now.Add(24 * time.Hour); retry.After(limit) {
				retry = limit
			}
			return r, &releaseProblem{kind: "rate_limit", until: retry.Unix()}
		}
		switch {
		case resp.StatusCode >= 500:
			return r, &releaseProblem{kind: "server"}
		case resp.StatusCode == 404:
			return r, &releaseProblem{kind: "missing"}
		}
		return r, &releaseProblem{kind: "http"}
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 256*1024+1))
	if e != nil {
		return r, e
	}
	if len(b) > 256*1024 {
		return r, &releaseProblem{kind: "metadata"}
	}
	if json.Unmarshal(b, &r) != nil {
		return r, &releaseProblem{kind: "metadata"}
	}
	if raw := resp.Header.Get("ETag"); validReleaseETag(raw) {
		r.etag = raw
	}
	return r, nil
}

const releaseAutoInterval = 4 * time.Minute

func releaseBackoff(kind string, failures int) time.Duration {
	if kind == "interrupted" || kind == "route_changed" {
		return 45 * time.Second
	}
	if kind == "rate_limit" {
		return time.Minute
	}
	// Other transient faults: 2, 4, 8, 16, then 30 minutes. A successful check
	// resets this, and a deliberate manual check may retry normal errors.
	return min(30*time.Minute, 2*time.Minute*time.Duration(1<<min(max(failures-1, 0), 4)))
}

func releaseWakeInterval() time.Duration {
	return 30*time.Second + time.Duration(rand.IntN(16))*time.Second
}

// No Windows service or push registration. A still-open desktop app may check
// again within about five minutes, with randomized wake times and rate-limit backoff.
// This scheduler runs in the tray/core independently of the dashboard process.
func (c *releaseChecker) autoLoop() {
	if c == nil {
		return
	}
	c.start(false)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.wg.Add(1)
	c.mu.Unlock()
	go func() {
		defer c.wg.Done()
		tick := time.NewTimer(releaseWakeInterval())
		defer tick.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-tick.C:
				c.start(false)
				tick.Reset(releaseWakeInterval())
			}
		}
	}()
}
