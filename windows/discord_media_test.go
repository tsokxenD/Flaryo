package main

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestDiscordMediaPolicyAcceptsOnlySelectedChannel(t *testing.T) {
	const home = `C:\Users\Example\AppData\Local`
	const selected = home + `\Discord\app-1.0.20\Discord.exe`
	const live = home + `\Discord\phoenix-2.1.0\Discord.exe`
	const media = home + `\Discord\phoenix-2.1.0\discord_media.exe`
	regular := func(s string) bool { return strings.EqualFold(s, live) || strings.EqualFold(s, media) }
	for _, p := range []string{live, media} {
		if !discordMediaPolicy(p, home, []string{selected}, regular) {
			t.Fatal("known Discord process lost its chosen direct rule")
		}
	}
	for _, p := range []string{home + `\DiscordPTB\app-1.0.20\DiscordPTB.exe`, home + `\Other\Discord.exe`, home + `\Discord\phoenix-2.1.0\Update.exe`} {
		if discordMediaPolicy(p, home, []string{selected}, func(string) bool { return true }) {
			t.Fatal("unrelated app inherited media rule")
		}
	}
	if discordMediaPolicy(media, home, []string{selected}, func(s string) bool { return s == media }) {
		t.Fatal("unverified media helper inherited rule")
	}
}

func TestDiscordDirectMediaPortsStayRestricted(t *testing.T) {
	r := newRelay()
	defer r.shutdown()
	const app = `C:\Apps\Discord.exe`
	r.resolveApp = func(string, string, []string) bool { return true }
	r.resolveDiscordMedia = func(_, _ string, apps []string) bool { return len(apps) == 1 && apps[0] == app }
	r.dialDirect = func(ctx context.Context, dst string) (net.Conn, error) {
		if dst != "example.com:5349" && dst != "example.com:3478" && dst != "example.com:50042" {
			t.Errorf("unexpected media address: %s", dst)
		}
		a, b := net.Pipe()
		go func() { defer b.Close(); _, _ = io.Copy(b, b) }()
		return a, nil
	}
	r.dialTor = func(context.Context, int, string) (net.Conn, error) {
		t.Error("media request must not be routed into Tor/Xray")
		a, b := net.Pipe()
		b.Close()
		return a, nil
	}
	s := httptest.NewServer(r.windowsProxy())
	defer s.Close()
	u, _ := url.Parse(s.URL)
	status := func(target string, expected string) (net.Conn, *bufio.Reader) {
		t.Helper()
		c, e := net.DialTimeout("tcp", u.Host, time.Second)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { c.Close() })
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		if _, e = io.WriteString(c, "CONNECT "+target+" HTTP/1.1\r\nHost: "+target+"\r\n\r\n"); e != nil {
			t.Fatal(e)
		}
		rd := bufio.NewReader(c)
		line, e := rd.ReadString('\n')
		if e != nil || !strings.HasPrefix(line, "HTTP/1.1 "+expected) {
			t.Fatalf("unexpected result: %s %v", line, e)
		}
		for {
			l, e := rd.ReadString('\n')
			if e != nil {
				t.Fatal(e)
			}
			if l == "\r\n" {
				break
			}
		}
		return c, rd
	}
	// Site rules still cannot bypass the special process requirement.
	r.setExclusions([]Rule{{Host: "example.com"}}, nil)
	denied, _ := status("example.com:5349", "403")
	denied.Close()
	r.setExclusions([]Rule{{Host: "example.com"}}, []string{app})
	media, rr := status("example.com:5349", "200")
	if _, e := io.WriteString(media, "x"); e != nil {
		t.Fatal(e)
	}
	if q, e := rr.ReadByte(); e != nil || q != 'x' {
		t.Fatalf("unusable media tunnel: %q %v", q, e)
	}
	media2, _ := status("example.com:3478", "200")
	media2.Close()
	high, _ := status("example.com:50042", "200")
	high.Close()
	bad, _ := status("127.0.0.1:5349", "403")
	bad.Close()
	bad, _ = status("example.com:2222", "403")
	bad.Close()
	r.setExclusions([]Rule{{Host: "example.com"}}, nil)
	if _, e := rr.ReadByte(); e != io.EOF {
		t.Fatalf("media connection not closed after removing app rule: %v", e)
	}
	if r.routeSummary().DiscordMedia != 3 {
		t.Fatal("aggregate media traffic not counted")
	}
}
