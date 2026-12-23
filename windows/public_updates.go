package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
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
const updateRepository = "tsokxenD/Emberlane"

func windowsReleaseAsset(tag string) string {
	return "Emberlane-" + strings.TrimPrefix(tag, "v") + "-Windows-Setup.zip"
}

var repositoryPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
var stableReleasePattern = regexp.MustCompile(`^v?(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

type publicRelease struct {
	Tag    string `json:"tag_name"`
	Draft  bool   `json:"draft"`
	Pre    bool   `json:"prerelease"`
	Assets []struct {
		Name  string `json:"name"`
		State string `json:"state"`
		Size  int64  `json:"size"`
		URL   string `json:"browser_download_url"`
	} `json:"assets"`
}
type updateStatus struct {
	State     string `json:"state"`
	Latest    string `json:"latest,omitempty"`
	URL       string `json:"url,omitempty"`
	Asset     string `json:"asset,omitempty"`
	CheckedAt int64  `json:"checkedAt,omitempty"`
}
type updateSaved struct {
	Repo string `json:"repo"`
	At   int64  `json:"checkedAt"`
	Tag  string `json:"tag,omitempty"`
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
}

func newerRelease(a, b string) bool {
	if !stableReleasePattern.MatchString(a) || !stableReleasePattern.MatchString(b) {
		return false
	}
	x, y := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := range x {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}
func (c *releaseChecker) safeURL(tag string) (string, string) {
	if !repositoryPattern.MatchString(c.repo) || !stableReleasePattern.MatchString(tag) || !strings.HasPrefix(tag, "v") {
		return "", ""
	}
	b := "https://github.com/" + c.repo + "/releases/"
	return b + "tag/" + tag, b + "download/" + tag + "/" + windowsReleaseAsset(tag)
}
func newReleaseChecker(root, repo, local string, f releaseFetch, launch func(string) error) *releaseChecker {
	ctx, stop := context.WithCancel(context.Background())
	c := &releaseChecker{root: root, repo: repo, local: local, fetch: f, launch: launch, ctx: ctx, stop: stop, state: "idle"}
	if data, e := os.ReadFile(filepath.Join(root, "public-updates.json")); e == nil && len(data) < 2048 {
		var r updateSaved
		if json.Unmarshal(data, &r) == nil && r.Repo == repo && r.At > 0 && r.At <= time.Now().Unix()+300 {
			c.entry = r
			if u, _ := c.safeURL(r.Tag); u != "" {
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
	v := updateStatus{State: c.state, CheckedAt: c.entry.At}
	if u, asset := c.safeURL(c.entry.Tag); u != "" {
		v.Latest = strings.TrimPrefix(c.entry.Tag, "v")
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
	now := time.Now()
	age := now.Sub(time.Unix(c.entry.At, 0))
	if c.entry.At != 0 && ((manual && age < 8*time.Second) || (!manual && age < 24*time.Hour)) {
		return
	}
	priorTag := c.entry.Tag
	c.entry = updateSaved{Repo: c.repo, Tag: priorTag, At: now.Unix()}
	c.state = "checking"
	c.saveLocked()
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	c.cancel = cancel
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		defer cancel()
		r, e := c.fetch(ctx, "https://api.github.com/repos/"+c.repo+"/releases/latest")
		c.mu.Lock()
		defer c.mu.Unlock()
		c.cancel = nil
		if c.closed {
			return
		}
		c.state = "error"
		_, asset := c.safeURL(r.Tag)
		ok := false
		for _, a := range r.Assets {
			if a.Name == windowsReleaseAsset(r.Tag) && a.State == "uploaded" && a.Size > 0 && a.URL == asset {
				ok = true
				break
			}
		}
		if e == nil && ctx.Err() == nil && !r.Draft && !r.Pre && asset != "" && ok {
			c.entry.Tag = r.Tag
			if newerRelease(r.Tag, c.local) {
				c.state = "available"
			} else {
				c.state = "current"
			}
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
	if endpoint != "https://api.github.com/repos/"+updateRepository+"/releases/latest" || !repositoryPattern.MatchString(updateRepository) {
		return publicRelease{}, errors.New("нет публичного репозитория")
	}
	a.conn.Lock()
	active := a.ownership.owns()
	want := a.desired.Load()
	using := a.tor.inUse()
	a.conn.Unlock()
	if !active && (want || using) {
		return publicRelease{}, errors.New("дождитесь подключения")
	}
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 16384, TLSHandshakeTimeout: 4 * time.Second, ResponseHeaderTimeout: 6 * time.Second}
	// When connected only the application's own loopback relay may carry the request.
	// Failure does not downgrade to direct. An intentional OFF state permits HTTPS to GitHub.
	if active {
		h, p, e := net.SplitHostPort(a.proxyAddr)
		ip := net.ParseIP(h)
		if e != nil || ip == nil || !ip.IsLoopback() || p == "" {
			return publicRelease{}, errors.New("нет локального маршрута")
		}
		tr.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: a.proxyAddr})
	} else {
		dial := &net.Dialer{Timeout: 5 * time.Second}
		tr.DialContext = func(ctx context.Context, n, addr string) (net.Conn, error) {
			if addr != "api.github.com:443" || a.desired.Load() || a.ownership.owns() {
				return nil, errors.New("маршрут изменился")
			}
			return dial.DialContext(ctx, n, addr)
		}
	}
	defer tr.CloseIdleConnections()
	return githubLatest(ctx, endpoint, tr)
}
func githubLatest(ctx context.Context, endpoint string, tr http.RoundTripper) (publicRelease, error) {
	var r publicRelease
	c := http.Client{Transport: tr, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if e != nil {
		return r, e
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Emberlane-Windows/"+version)
	resp, e := c.Do(req)
	if e != nil {
		return r, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return r, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, 256*1024+1))
	if e != nil || len(b) > 256*1024 {
		return r, errors.New("ответ GitHub недоступен")
	}
	e = json.Unmarshal(b, &r)
	return r, e
}

// No Windows service or push registration. A still-open desktop app may check
// again after the persisted 24-hour window; manual checks are separately bounded.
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
		tick := time.NewTicker(time.Hour)
		defer tick.Stop()
		for {
			select {
			case <-c.ctx.Done():
				return
			case <-tick.C:
				c.start(false)
			}
		}
	}()
}
