package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testProfileUser = "00000000-0000-4000-8000-000000000001"
const testProfileLink = "vless://" + testProfileUser + "@relay.example:443?type=tcp&security=tls&encryption=none#Example%20TLS"

func TestSubscriptionRepresentationAndUnsafeFields(t *testing.T) {
	source := "#profile-title: Example provider\n" + testProfileLink + "\n" + testProfileLink + "\n"
	for _, raw := range []string{source, base64.StdEncoding.EncodeToString([]byte(source)), base64.RawURLEncoding.EncodeToString([]byte(source))} {
		title, s, err := parseProfileSubscription([]byte(raw), "")
		if err != nil || title != "Example provider" || len(s) != 1 || s[0].Name != "Example TLS" || s[0].Security != "tls" {
			t.Fatalf("unexpected profile metadata")
		}
	}
	key := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{77}, 32))
	example := "vless://" + testProfileUser + "@relay.example:443?type=tcp&security=reality&fp=chrome&pbk=" + key + "&sni=front.example&sid=ae04#Example"
	s, err := parseProfileURI(example)
	if err != nil || s.PublicKey != key || s.ServerName != "front.example" {
		t.Fatal("profile fields not preserved")
	}
	for _, x := range []string{"happ://cryptoExample", "incy://crypt1/example", strings.Replace(testProfileLink, "relay.example", "127.0.0.1", 1), strings.Replace(testProfileLink, "type=tcp", "type=ws", 1), strings.Replace(testProfileLink, "&security=tls", "&security=tls&allowInsecure=1", 1), strings.Replace(testProfileLink, "type=tcp", "type=raw&type=tcp", 1), strings.Replace(testProfileLink, "security=tls", "security=none", 1), strings.Replace(testProfileLink, "#", "&sni=bad%0Ahost#", 1)} {
		if _, err := parseProfileURI(x); err == nil {
			t.Fatal("unsafe or unsupported profile accepted")
		}
	}
}
func TestProfileStaticExtraction(t *testing.T) {
	data := `{"remarks":" provider ","routing":{"rules":[{"outboundTag":"ignored"}]},"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"relay.example","port":443,"users":[{"id":"` + testProfileUser + `","encryption":"none"}]}]},"streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"allowInsecure":false}}},{"protocol":"freedom"}]}`
	_, p, e := parseProfileSubscription([]byte("["+data+"]"), "")
	if e != nil || len(p) != 1 || p[0].Name != "provider" {
		t.Fatal("static outbound missing")
	}
	if _, e = parseProfileJSON([]byte(strings.Replace(data, "false", "true", 1))); e == nil {
		t.Fatal("TLS verification downgrade accepted")
	}
	buf, e := xrayProfileConfig(p[0], profileAuth{12340, "user", "pw"})
	if e != nil || bytes.Contains(buf, []byte("freedom")) || bytes.Contains(buf, []byte("ignored")) || bytes.Contains(buf, []byte("routing")) || bytes.Contains(buf, []byte("provider")) || !bytes.Contains(buf, []byte(`"allowInsecure":false`)) {
		t.Fatal("received untrusted configuration leaked into engine")
	}
}
func TestProfileBookPrivateViewAndRefresh(t *testing.T) {
	root := t.TempDir()
	b := newProfileBook(root)
	input := "https://provider.example/demo-subscription-token"
	x, _ := parseProfileURI(testProfileLink)
	mockSealer := func(b []byte, _ bool) ([]byte, error) {
		c := append([]byte(nil), b...)
		for i := range c {
			c[i] ^= 0xa3
		}
		return c, nil
	}
	b.crypt = mockSealer
	b.fetch = func(_ context.Context, s string) (string, []profileServer, *profileUsage, error) {
		if s != input {
			t.Fatal("address changed")
		}
		return "Fixture plan", []profileServer{x}, subscriptionUsage("upload=0;download=2000;total=7000;expire=1893456000", nil, time.Unix(1700000000, 0)), nil
	}
	p, e := b.preview(context.Background(), input)
	if e != nil {
		t.Fatal(e)
	}
	if p.Title != "Fixture plan" || len(b.list()) != 0 {
		t.Fatal("preview saved without confirmation")
	}
	if e = b.save(p.ID, "", "0"); e != nil {
		t.Fatal(e)
	}
	view, _ := json.Marshal(b.list())
	encrypted, e := os.ReadFile(filepath.Join(root, "profiles.dat"))
	if e != nil {
		t.Fatal(e)
	}
	for _, secret := range []string{input, testProfileUser, x.Address} {
		if bytes.Contains(view, []byte(secret)) || bytes.Contains(encrypted, []byte(secret)) {
			t.Fatal("unsealed profile exposed")
		}
	}
	b.fetch = func(context.Context, string) (string, []profileServer, *profileUsage, error) {
		return "", nil, nil, errors.New("offline")
	}
	if e = b.refresh(context.Background(), p.ID); e == nil || len(b.list()) != 1 {
		t.Fatal("failed refresh removed profile")
	}
	b.fetch = func(context.Context, string) (string, []profileServer, *profileUsage, error) {
		q := x
		q.Address = "new.example"
		return "", []profileServer{q}, nil, nil
	}
	if e = b.refresh(context.Background(), p.ID); e != nil {
		t.Fatal(e)
	}
	if _, ok := b.get(p.ID); ok || len(b.list()) != 1 {
		t.Fatal("changed server must be selected manually")
	}
}
func TestProfileDeepLinkRejectsUnexpectedHostsOrArguments(t *testing.T) {
	good := "https://provider.example/a?z=2"
	raw := "emberlane://import?url=" + url.QueryEscape(good)
	if got, e := profileLink(raw); e != nil || got != good {
		t.Fatal("URL not passed intact")
	}
	for _, s := range []string{"happ://cryptoX", raw + "&url=again", "emberlane://import?url=http%3A%2F%2Flocalhost", "emberlane://import?url=https%3A%2F%2Fu%3Ap%40foo.example", "emberlane://import?url=https%3A%2F%2Ffoo.example%3A8443"} {
		if _, e := profileLink(s); e == nil {
			t.Fatal("invalid launch accepted")
		}
	}
}
func TestProfileOfficialXrayConfig(t *testing.T) {
	bin := os.Getenv("EMBER_XRAY")
	if bin == "" {
		t.Skip("official runtime path not configured")
	}
	key := base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{77}, 32))
	links := []string{testProfileLink, "vless://" + testProfileUser + "@relay.example:443?type=raw&security=reality&fp=chrome&pbk=" + key + "&sni=front.example&sid=ae04"}
	for _, line := range links {
		p, e := parseProfileURI(line)
		if e != nil {
			t.Fatal("invalid fixture")
		}
		b, e := xrayProfileConfig(p, profileAuth{12340, "fixture_user", "fixture_password"})
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(bin, "run", "-test", "-c", "stdin:")
		cmd.Stdin = bytes.NewReader(b)
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("official Xray rejected synthetic %s config: %s", p.Security, out)
		}
	}
}

func TestProfileProviderUsage(t *testing.T) {
	now := time.Unix(1700000000, 0)
	raw := "#subscription-userinfo: upload=10;download=90;total=1000;expire=1800000000000\n" + testProfileLink
	for _, body := range [][]byte{[]byte(raw), []byte(base64.StdEncoding.EncodeToString([]byte(raw)))} {
		u := subscriptionUsage("", body, now)
		if u == nil || u.Used == nil || *u.Used != 100 || *u.Limit != 1000 || *u.Expires != 1800000000 || u.CheckedAt != now.UnixMilli() {
			t.Fatal("provider metadata not decoded")
		}
		u = subscriptionUsage("upload=0;download=0;total=0;expire=0", body, now)
		if u == nil || u.Used == nil || *u.Used != 0 || u.Limit != nil || u.Expires != nil {
			t.Fatal("zero usage or unknown quota incorrectly interpreted")
		}
	}
	if subscriptionUsage("upload=9;download=n/a;expire=-1;total=0", nil, now) != nil {
		t.Fatal("unknown stats fabricated")
	}
}

func TestSubscriptionHTTPSFixture(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/fixture" || r.Header.Get("User-Agent") != "Emberlane subscription importer" {
			t.Error("unexpected subscription request")
		}
		w.Header().Set("profile-title", "base64:"+base64.StdEncoding.EncodeToString([]byte("Fixture title\nNot a title")))
		w.Header().Set("subscription-userinfo", "upload=10;download=230;total=10000000000;expire=1900000000")
		_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString([]byte(testProfileLink))))
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL + "/fixture")
	name, s, usage, e := getProfileResponse(context.Background(), srv.Client(), u)
	if e != nil || name != "Fixture title" || len(s) != 1 || usage == nil || usage.Used == nil || *usage.Used != 240 || *usage.Limit != 10000000000 {
		t.Fatal("failed real fixture request or corrupted plan metadata")
	}
}
