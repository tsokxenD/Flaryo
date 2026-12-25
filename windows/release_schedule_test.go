package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFastReleaseScheduleAndConditionalCache(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	var calls atomic.Int32
	r := assetFixture("v1.0.3")
	etag := `W/"release-fixture"`
	r.etag = etag
	fetch := func(ctx context.Context, _ string) (publicRelease, error) {
		n := calls.Add(1)
		cached, _ := ctx.Value(releaseETagKey{}).(string)
		if n == 1 {
			if cached != "" {
				t.Error("unexpected initial ETag")
			}
			return r, nil
		}
		if cached != etag {
			t.Error("cache lost")
		}
		if n == 2 {
			return publicRelease{notModified: true, etag: etag}, nil
		}
		return r, nil
	}
	c := newReleaseChecker(t.TempDir(), updateRepository, "1.0.2", fetch, nil)
	c.now = func() time.Time { return now }
	defer c.close()
	c.start(false)
	c.wg.Wait()
	before := c.view()
	if before.State != "available" || !before.Installable || before.Latest != "1.0.3" {
		t.Fatal(before)
	}
	now = now.Add(3*time.Minute + 59*time.Second)
	c.start(false)
	c.wg.Wait()
	if calls.Load() != 1 {
		t.Fatal("too frequent")
	}
	now = now.Add(time.Second)
	c.start(false)
	c.wg.Wait()
	after := c.view()
	if calls.Load() != 2 || after.State != "available" || !after.Installable || before.Latest != after.Latest || before.Asset != after.Asset {
		t.Fatal(after)
	}
	c.start(true)
	c.wg.Wait()
	if calls.Load() != 3 {
		t.Fatal("manual blocked")
	}
	for i := 0; i < 60; i++ {
		d := releaseWakeInterval()
		if d < 30*time.Second || d > 45*time.Second {
			t.Fatal(d)
		}
	}
}

func TestReleaseBackoffAndGlobalRateLimit(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	n := 0
	c := newReleaseChecker(t.TempDir(), updateRepository, "1.0.2", func(context.Context, string) (publicRelease, error) {
		n++
		if n < 3 {
			return publicRelease{}, errors.New("network")
		}
		return publicRelease{}, &releaseProblem{kind: "rate_limit", until: now.Add(9 * time.Minute).Unix()}
	}, nil)
	c.now = func() time.Time { return now }
	defer c.close()
	c.start(false)
	c.wg.Wait()
	if v := c.view(); v.RetryAt != now.Add(2*time.Minute).Unix() {
		t.Fatal(v)
	}
	now = now.Add(time.Minute)
	c.start(false)
	c.wg.Wait()
	if n != 1 {
		t.Fatal("backoff skipped")
	}
	c.start(true)
	c.wg.Wait()
	if v := c.view(); v.RetryAt != now.Add(4*time.Minute).Unix() {
		t.Fatal(v)
	}
	now = now.Add(4 * time.Minute)
	c.start(false)
	c.wg.Wait()
	if v := c.view(); v.Reason != "rate_limit" || v.RetryAt != now.Add(9*time.Minute).Unix() {
		t.Fatal(v)
	}
	c.start(true)
	c.wg.Wait()
	if n != 3 {
		t.Fatal("mandatory retry bypass")
	}
}

func TestConditionalReleaseHTTP(t *testing.T) {
	etag := `"valid-etag"`
	r := assetFixture("v1.0.3")
	body, _ := json.Marshal(r)
	tr := iconTransport(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("If-None-Match") == etag {
			return iconHTTP(req, http.StatusNotModified, nil, ""), nil
		}
		response := iconHTTP(req, 200, body, "")
		response.Header.Set("ETag", etag)
		return response, nil
	})
	got, e := githubLatest(context.Background(), "https://api.github.com/example", tr)
	if e != nil || got.etag != etag || got.notModified {
		t.Fatal(got, e)
	}
	ctx := context.WithValue(context.Background(), releaseETagKey{}, etag)
	got, e = githubLatest(ctx, "https://api.github.com/example", tr)
	if e != nil || !got.notModified || got.etag != etag {
		t.Fatal(got, e)
	}
	bad := iconTransport(func(req *http.Request) (*http.Response, error) {
		return iconHTTP(req, http.StatusNotModified, nil, ""), nil
	})
	if _, e = githubLatest(context.Background(), "https://api.github.com/example", bad); e == nil {
		t.Fatal("unconditional 304")
	}
	for _, s := range []string{"x", `W/x`, "\"a\r\nb\"", strings.Repeat("a", 520), `"a"b"`} {
		if validReleaseETag(s) {
			t.Fatal("unsafe ETag", s)
		}
	}
}
