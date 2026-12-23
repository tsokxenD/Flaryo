package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func iconSample() []byte {
	p := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			p.Set(x, y, color.RGBA{235, 40, 10, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, p)
	return b.Bytes()
}

type iconTransport func(*http.Request) (*http.Response, error)

func (f iconTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func iconHTTP(r *http.Request, code int, b []byte, location string) *http.Response {
	hd := http.Header{}
	if location != "" {
		hd.Set("Location", location)
	}
	return &http.Response{StatusCode: code, Header: hd, Body: io.NopCloser(bytes.NewReader(b)), Request: r}
}
func TestIconDiscoverOnlyOwnerHTTPS(t *testing.T) {
	var seen []string
	allowed := func(h string) bool { return h == "brand.org" }
	tiny := iconSample()
	tr := iconTransport(func(r *http.Request) (*http.Response, error) {
		if !allowed(r.URL.Hostname()) || r.URL.Scheme != "https" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" {
			t.Fatal("unexpected domain/header")
		}
		seen = append(seen, r.URL.Path)
		switch r.URL.Path {
		case "/favicon.ico":
			return iconHTTP(r, 302, nil, "http://127.0.0.1/data"), nil
		case "/":
			return iconHTTP(r, 200, []byte(`<html><head><link rel="icon" href="https://third.test/icon.png"><link rel="icon" href="http://brand.org/x"><link rel="icon" href="/active.svg"><link rel="icon" href="/brand.png"></head><body>`), ""), nil
		case "/brand.png":
			return iconHTTP(r, 200, tiny, ""), nil
		}
		return nil, errors.New("bad resource")
	})
	out, err := discoverSiteIcon(context.Background(), "brand.org", allowed, tr)
	if err != nil || len(out) == 0 || strings.Join(seen, " ") != "/favicon.ico / /brand.png" {
		t.Fatal(seen, err)
	}
}
func TestIconPinsPublicAddress(t *testing.T) {
	allow := func(h string) bool { return h == "brand.org" }
	calls := 0
	for _, bad := range []string{"127.0.0.1", "10.0.0.21", "169.254.169.254", "168.63.129.16", "::1", "fc00::1", "fe80::1", "::ffff:127.0.0.22", "64:ff9b::a9fe:a9fe", "2002:a00:1::1"} {
		_, e := pinnedIconDial(context.Background(), "tcp", "brand.org:443", allow, func(context.Context, string, string) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr(bad)}, nil
		}, func(context.Context, string, string) (net.Conn, error) { calls++; return nil, nil })
		if e == nil || calls != 0 {
			t.Fatalf("blocked address dialled: %s", bad)
		}
	}
	var lookup, dial int
	one := netip.MustParseAddr("93.184.216.34")
	_, _ = pinnedIconDial(context.Background(), "tcp", "brand.org:443", allow, func(_ context.Context, n, h string) ([]netip.Addr, error) {
		lookup++
		if n != "ip" || h != "brand.org." {
			t.Fatal(n, h)
		}
		return []netip.Addr{one}, nil
	}, func(_ context.Context, n, x string) (net.Conn, error) {
		dial++
		if x != "93.184.216.34:443" {
			t.Fatal("not pinned")
		}
		return nil, errors.New("test")
	})
	if lookup != 1 || dial != 1 {
		t.Fatal(lookup, dial)
	}
}
func TestIconCacheLifecycle(t *testing.T) {
	root := t.TempDir()
	var calls atomic.Int32
	allowJob := make(chan struct{}, 4)
	sample := iconSample()
	run := func(c context.Context, h string, ok func(string) bool) ([]byte, error) {
		calls.Add(1)
		if !ok(h) || ok("foreign.org") {
			t.Fatal("scope")
		}
		select {
		case <-c.Done():
			return nil, c.Err()
		case <-allowJob:
		}
		return sample, nil
	}
	rules := []Rule{{Host: "brand.org"}}
	s := newSiteIcons(root, rules, run)
	if len(s.read("brand.org")) > 0 || calls.Load() != 0 {
		t.Fatal("network on read/startup")
	}
	s.syncRules(append(rules, Rule{Host: "second.org"}), false)
	if calls.Load() != 0 {
		t.Fatal("auto-off fetched")
	}
	if e := s.refresh("unknown.org"); e == nil {
		t.Fatal("unlisted fetch")
	}
	if e := s.refresh("brand.org"); e != nil {
		t.Fatal(e)
	}
	_ = s.refresh("brand.org")
	allowJob <- struct{}{}
	until := time.Now().Add(time.Second)
	for len(s.read("brand.org")) == 0 && time.Now().Before(until) {
		time.Sleep(2 * time.Millisecond)
	}
	if calls.Load() != 1 || len(s.read("brand.org")) == 0 {
		t.Fatal("dedupe/cache")
	}
	s.close()
	s = newSiteIcons(root, rules, run)
	defer s.close()
	if len(s.read("brand.org")) == 0 || calls.Load() != 1 {
		t.Fatal("disk cache lost or automatic network on restart")
	}
	s.syncRules(nil, true)
	if len(s.read("brand.org")) != 0 {
		t.Fatal("deleted still available")
	}
	if _, e := os.Stat(filepath.Join(s.base, fileIconKey("brand.org"))); !os.IsNotExist(e) {
		t.Fatal("private cache not removed")
	}
	s.syncRules(rules, true)
	until = time.Now().Add(time.Second)
	for calls.Load() < 2 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	s.syncRules(nil, true)
	allowJob <- struct{}{}
	time.Sleep(5 * time.Millisecond)
	if len(s.read("brand.org")) != 0 {
		t.Fatal("stale completion resurrected icon")
	}
}

func TestIconVisibleBackfillsWholeSavedList(t *testing.T) {
	root := t.TempDir()
	var rules []Rule
	for i := range 90 {
		rules = append(rules, Rule{Host: fmt.Sprintf("brand%d.org", i)})
	}
	var count atomic.Int32
	png := iconSample()
	release := make(chan struct{})
	s := newSiteIcons(root, rules, func(c context.Context, h string, scope func(string) bool) ([]byte, error) {
		select {
		case <-c.Done():
			return nil, c.Err()
		case <-release:
		}
		count.Add(1)
		return png, nil
	})
	defer s.close()
	if count.Load() != 0 {
		t.Fatal("startup should stay silent")
	}
	s.visible()
	s.visible()
	close(release)
	until := time.Now().Add(8 * time.Second)
	for s.revision() < 90 && time.Now().Before(until) {
		time.Sleep(3 * time.Millisecond)
	}
	for _, r := range rules {
		if len(s.read(r.Host)) == 0 {
			t.Fatal("missing cache", r.Host)
		}
	}
	s.visible()
	if count.Load() != 90 {
		t.Fatal("duplicate or missing queued job", count.Load())
	}
}

func TestIconHeadCommonHTML(t *testing.T) {
	u, _ := url.Parse("https://brand.org/hello/")
	scope := func(h string) bool { return h == "brand.org" }
	raw := []byte(`<!DOCTYPE html><html><head><TITLE>Значок</TITLE><!-- <link rel=icon href=/decoy> --><ScRiPt nonce="1>0">if (x < 3) html = '<link rel=icon href=/fake>';</ScRiPt><base href=/static/><link href=icons/main.png?one=1&amp;b=2 rel="shortcut icon"><link rel=icon href='https://foreign.org/no'><body><link rel=icon href=/other>`)
	links := iconCandidates(raw, u, "brand.org", scope)
	if len(links) != 1 || links[0].String() != "https://brand.org/static/icons/main.png?one=1&b=2" {
		t.Fatal(links)
	}
}
