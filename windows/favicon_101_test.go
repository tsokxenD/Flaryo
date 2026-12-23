package main

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestIcon101WildcardFirstPartyCDN(t *testing.T) {
	s := newSiteIcons(t.TempDir(), []Rule{{Host: "brand.org", Subdomains: true}}, nil)
	defer s.close()
	// Same scope as a worker, with rule changes checked live.
	a := s.allowed["brand.org"]
	allowed := func(h string) bool {
		return s.jobAllows(iconJob{h: "brand.org", seq: a.seq, ctx: context.Background()}, h)
	}
	if !allowed("static.brand.org") || allowed("similarbrand.org") || allowed("brand.org.other.net") {
		t.Fatal("wrong wildcard scope")
	}
	var seen []string
	tr := iconTransport(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.URL.Host+r.URL.Path)
		if r.URL.Host == "static.brand.org" && r.URL.Path == "/v3/brand.png" {
			return iconHTTP(r, 200, iconSample(), ""), nil
		}
		if r.URL.Path == "/" {
			return iconHTTP(r, 200, []byte(`<head><link rel="icon" href="https://thirdparty.net/favicon.ico"><link rel="icon" href="https://static.brand.org/v3/brand.png"></head>`), ""), nil
		}
		return iconHTTP(r, 404, nil, ""), nil
	})
	if _, e := discoverSiteIcon(context.Background(), "brand.org", allowed, tr); e != nil {
		t.Fatal(seen, e)
	}
	if !reflect.DeepEqual(seen, []string{"brand.org/favicon.ico", "brand.org/", "static.brand.org/v3/brand.png"}) {
		t.Fatal(seen)
	}
	s.syncRules([]Rule{{Host: "brand.org"}}, false)
	if allowed("static.brand.org") {
		t.Fatal("old job outlived its rule")
	}
	a = s.allowed["brand.org"]
	if allowed("static.brand.org") {
		t.Fatal("exact rule accidentally permitted additional origin")
	}
}
func TestIcon101ManifestAfterAllowedRedirect(t *testing.T) {
	s := newSiteIcons(t.TempDir(), []Rule{{Host: "brand.org", Subdomains: true}}, nil)
	defer s.close()
	a := s.allowed["brand.org"]
	allowed := func(h string) bool {
		return s.jobAllows(iconJob{h: "brand.org", seq: a.seq, ctx: context.Background()}, h)
	}
	var seen []string
	tr := iconTransport(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.URL.Host+r.URL.Path)
		switch r.URL.Host + r.URL.Path {
		case "brand.org/":
			return iconHTTP(r, 302, nil, "https://www.brand.org/ui/"), nil
		case "www.brand.org/ui/":
			return iconHTTP(r, 200, []byte(`<head><link rel="manifest" href="/a/app.webmanifest"></head>`), ""), nil
		case "www.brand.org/a/app.webmanifest":
			return iconHTTP(r, 302, nil, "https://static.brand.org/v2/site.json"), nil
		case "static.brand.org/v2/site.json":
			return iconHTTP(r, 200, []byte(`{"icons":[{"src":"https://tracker.net/z.png"},{"src":"vector.svg"},{"src":"icons/pwa.png","type":"image/png"}]}`), ""), nil
		case "static.brand.org/v2/icons/pwa.png":
			return iconHTTP(r, 200, iconSample(), ""), nil
		}
		return iconHTTP(r, 404, nil, ""), nil
	})
	b, e := discoverSiteIcon(context.Background(), "brand.org", allowed, tr)
	if e != nil || len(b) == 0 || len(seen) != 6 {
		t.Fatal(seen, e)
	}
}
func TestIcon101ConventionalPNGAndExternalBase(t *testing.T) {
	allowed := func(h string) bool { return h == "brand.org" }
	for _, absolute := range []bool{true, false} {
		var seen []string
		tr := iconTransport(func(r *http.Request) (*http.Response, error) {
			if !allowed(r.URL.Host) {
				t.Fatal(r.URL.Host)
			}
			seen = append(seen, r.URL.Path)
			switch r.URL.Path {
			case "/":
				if absolute {
					return iconHTTP(r, 200, []byte(`<head><base href="https://cdn.example.net/x/"><link rel=icon href="decoy.png"><link rel=icon href="https://brand.org/real.png"></head>`), ""), nil
				}
				return iconHTTP(r, 200, []byte("<head></head>"), ""), nil
			case "/real.png", "/favicon.png":
				return iconHTTP(r, 200, iconSample(), ""), nil
			}
			return iconHTTP(r, 404, nil, ""), nil
		})
		_, e := discoverSiteIcon(context.Background(), "brand.org", allowed, tr)
		if e != nil || seen[2] != "/real.png" && absolute {
			t.Fatal(seen, e)
		}
	}
}

func TestIcon101BadManifestAndRevokedAccess(t *testing.T) {
	for _, m := range []string{strings.Repeat(" ", 32769), "{oops", `{"icons":[{"src":"file:///private"},{"src":"http://brand.org/a.png"},{"src":"../raw.svg"},{"src":"https://other.org/icon.png"},{"src":"https://127.0.0.1/"}]}`} {
		var seen []string
		tr := iconTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.Hostname() != "brand.org" {
				t.Fatal("external destination", r.URL.Host)
			}
			seen = append(seen, r.URL.Path)
			switch r.URL.Path {
			case "/":
				return iconHTTP(r, 200, []byte(`<head><link href="/site.json" rel="manifest"></head>`), ""), nil
			case "/site.json":
				return iconHTTP(r, 200, []byte(m), ""), nil
			case "/apple-touch-icon.png":
				return iconHTTP(r, 200, iconSample(), ""), nil
			}
			return iconHTTP(r, 404, nil, ""), nil
		})
		if _, e := discoverSiteIcon(context.Background(), "brand.org", func(h string) bool { return h == "brand.org" }, tr); e != nil || !reflect.DeepEqual(seen, []string{"/favicon.ico", "/", "/site.json", "/favicon.png", "/apple-touch-icon.png"}) {
			t.Fatal(seen, e)
		}
	}
	// Removed wildcard permission must stop a redirect without attempting another request.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := newSiteIcons(t.TempDir(), []Rule{{Host: "brand.org", Subdomains: true}}, nil)
	defer s.close()
	j := iconJob{h: "brand.org", seq: s.allowed["brand.org"].seq, ctx: ctx}
	hits := 0
	tr := iconTransport(func(r *http.Request) (*http.Response, error) {
		hits++
		s.syncRules(nil, false)
		return iconHTTP(r, 302, nil, "https://assets.brand.org/logo.png"), nil
	})
	_, e := discoverSiteIcon(ctx, "brand.org", func(h string) bool { return s.jobAllows(j, h) }, tr)
	if e == nil || hits != 1 {
		t.Fatal("revoked job dialled", hits, e)
	}
}
