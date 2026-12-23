package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testedRelease(repo, tag string) publicRelease {
	r := publicRelease{Tag: tag}
	d := map[string]any{"name": windowsReleaseAsset(tag), "size": 1132711, "state": "uploaded", "browser_download_url": "https://github.com/" + repo + "/releases/download/" + tag + "/" + windowsReleaseAsset(tag)}
	b, _ := json.Marshal([]any{d})
	_ = json.Unmarshal(b, &r.Assets)
	return r
}
func TestPublicReleasePolicy(t *testing.T) {
	for _, x := range []struct {
		a, b string
		yes  bool
	}{{"v1.10.0", "1.2.0", true}, {"v1.0.0", "1.0.0", false}, {"v1.0.1-rc.1", "1.0.0", false}, {"v1.0.1", "1.0.0", true}, {"1.00.2", "1.0.0", false}, {"v0.99.99", "1.0.0", false}} {
		if newerRelease(x.a, x.b) != x.yes {
			t.Fatal(x)
		}
	}
	repo := "sample/Emberlane"
	root := t.TempDir()
	var calls atomic.Int32
	done := func(c *releaseChecker) { t.Helper(); c.wg.Wait() }
	fetch := func(ctx context.Context, u string) (publicRelease, error) {
		calls.Add(1)
		if u != "https://api.github.com/repos/"+repo+"/releases/latest" {
			t.Error("unexpected origin")
		}
		return testedRelease(repo, "v1.1.0"), nil
	}
	var visited string
	c := newReleaseChecker(root, repo, "1.0.0", fetch, func(u string) error { visited = u; return nil })
	c.start(false)
	done(c)
	v := c.view()
	if v.State != "available" || v.Latest != "1.1.0" || v.Asset != "https://github.com/sample/Emberlane/releases/download/v1.1.0/Emberlane-1.1.0-Windows-Setup.zip" || c.open() != nil || visited != v.URL {
		t.Fatal(v)
	}
	c.close()
	c = newReleaseChecker(root, repo, "1.0.0", fetch, nil)
	defer c.close()
	c.start(false)
	done(c)
	if calls.Load() != 1 || c.view().State != "available" {
		t.Fatal("duplicate automatic check or missing cache")
	}
	c.entry.At = time.Now().Add(-25 * time.Hour).Unix()
	c.start(false)
	done(c)
	if calls.Load() != 2 {
		t.Fatal("24h retry missing")
	}
	for _, kind := range []string{"draft", "pre", "foreign", "android", "old"} {
		t.Run(kind, func(t *testing.T) {
			r := testedRelease(repo, "v1.1.0")
			switch kind {
			case "draft":
				r.Draft = true
			case "pre":
				r.Pre = true
			case "foreign":
				r.Assets[0].URL = "https://elsewhere.invalid/a"
			case "android":
				r.Assets[0].Name = "Emberlane-1.1.0-Android.apk"
			case "old":
				r = testedRelease(repo, "v0.9.0")
			}
			x := newReleaseChecker(t.TempDir(), repo, "1.0.0", func(context.Context, string) (publicRelease, error) { return r, nil }, nil)
			x.start(true)
			done(x)
			defer x.close()
			if x.view().State == "available" || x.open() == nil {
				t.Fatal("incorrect notice")
			}
		})
	}
}
func TestGithubMetadataNoFollowNoCredentials(t *testing.T) {
	count := 0
	tr := iconTransport(func(req *http.Request) (*http.Response, error) {
		count++
		if req.Host != "api.github.com" || req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("unexpected credential/host")
		}
		return iconHTTP(req, 302, nil, "https://elsewhere.invalid/data"), nil
	})
	_, err := githubLatest(context.Background(), "https://api.github.com/repos/demo/Emberlane/releases/latest", tr)
	if err == nil || count != 1 {
		t.Fatal("unsafe redirect")
	}
}

func TestUpdateMetadataMustUseActiveRoute(t *testing.T) {
	var probes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probes.Add(1)
		if r.Method != "CONNECT" || r.Host != "api.github.com:443" {
			t.Error("wrong metadata tunnel")
		}
		http.Error(w, "offline fixture", http.StatusBadGateway)
	}))
	defer srv.Close()
	a := &application{ownership: &proxyOwnership{enabled: true}, tor: &torManager{}, proxyAddr: strings.TrimPrefix(srv.URL, "http://")}
	ep := "https://api.github.com/repos/" + updateRepository + "/releases/latest"
	if _, e := a.fetchRelease(context.Background(), ep); e == nil || probes.Load() != 1 {
		t.Fatal("metadata should fail at active test relay")
	}
	a.ownership.enabled = false
	a.desired.Store(true)
	if _, e := a.fetchRelease(context.Background(), ep); e == nil || probes.Load() != 1 {
		t.Fatal("pending connection must fail without a direct request")
	}
	if _, e := a.fetchRelease(context.Background(), "https://elsewhere.invalid"); e == nil {
		t.Fatal("alternate update source")
	}
}
