package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestMoatMetadataFallbackGate(t *testing.T) {
	for _, item := range []struct {
		kind    string
		allowed bool
	}{
		{"network", true}, {"timeout", true}, {"dns", true}, {"denied", false},
		{"rate", false}, {"tls", false}, {"response", false}, {"empty", false},
	} {
		t.Run(item.kind, func(t *testing.T) {
			calls := 0
			_, err := discoverWebTunnel(context.Background(), func(context.Context) ([]string, error) {
				return nil, &bridgeFetchError{Kind: item.kind}
			}, func(context.Context) ([]string, error) { calls++; return []string{fixtureBridge}, nil })
			if item.allowed != (calls == 1) || (err == nil) != item.allowed {
				t.Fatalf("fallback %d / %v", calls, err)
			}
		})
	}
}

func TestMetadataPTProtocolRequiresLoopbackAndVersion(t *testing.T) {
	for _, s := range []struct {
		version, addr string
		want          bool
	}{{"1", "127.0.0.1:8921", true}, {"1", "[::1]:8921", true}, {"1", "192.0.2.1:8921", false}, {"2", "127.0.0.1:8921", false}} {
		p := ptMethod{}
		p.read("VERSION " + s.version)
		p.read("CMETHOD meek_lite socks5 " + s.addr)
		p.read("CMETHODS DONE")
		if (p.addr != "") != s.want {
			t.Fatal("invalid PT endpoint verification")
		}
	}
}

func fakeMOATSOCKS(c net.Conn, expectedAddr string) error {
	read := func(n int) ([]byte, error) { b := make([]byte, n); _, e := io.ReadFull(c, b); return b, e }
	header, e := read(2)
	if e != nil || header[0] != 5 {
		return errors.New("SOCKS header")
	}
	methods, e := read(int(header[1]))
	if e != nil || !bytes.Contains(methods, []byte{2}) {
		return errors.New("no RFC1929 method")
	}
	if _, e = c.Write([]byte{5, 2}); e != nil {
		return e
	}
	h, e := read(2)
	if e != nil || h[0] != 1 {
		return errors.New("PT auth header")
	}
	user, e := read(int(h[1]))
	if e != nil || string(user) != "targets="+moatTargets {
		return errors.New("fixed PT arguments weren't sent")
	}
	n, e := read(1)
	if e != nil || n[0] != 1 {
		return errors.New("PT auth password length")
	}
	pw, e := read(1)
	if e != nil || pw[0] != 0 {
		return errors.New("PT auth password not NUL")
	}
	if _, e = c.Write([]byte{1, 0}); e != nil {
		return e
	}
	dst, e := read(4)
	if e != nil || !bytes.Equal(dst, []byte{5, 1, 0, 1}) {
		return errors.New("SOCKS request header")
	}
	a, e := read(6)
	if e != nil {
		return e
	}
	actual := net.JoinHostPort(net.IP(a[:4]).String(), strconv.Itoa(int(binary.BigEndian.Uint16(a[4:]))))
	if actual != expectedAddr {
		return errors.New("unexpected metadata destination")
	}
	remote, e := net.Dial("tcp", actual)
	if e != nil {
		return e
	}
	defer remote.Close()
	if _, e = c.Write([]byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}); e != nil {
		return e
	}
	done := make(chan struct{})
	go func() { _, _ = io.Copy(remote, c); _ = remote.Close(); close(done) }()
	_, _ = io.Copy(c, remote)
	_ = c.Close()
	<-done
	return nil
}

func TestMoatMetadataOverSOCKSWithTLSAndHardScope(t *testing.T) {
	var posts atomic.Int32
	api := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/moat/circumvention/settings" {
			t.Error("unexpected API route")
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"settings":[{"bridge":{"type":"webtunnel","bridge_strings":[%q]}}]}`, fixtureBridge)
	}))
	defer api.Close()
	socks, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer socks.Close()
	done := make(chan error, 2)
	go func() {
		for i := 0; i < 2; i++ {
			c, e := socks.Accept()
			if e != nil {
				done <- e
				return
			}
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			go func() { defer c.Close(); done <- fakeMOATSOCKS(c, api.Listener.Addr().String()) }()
		}
	}()
	base := api.URL + "/moat/circumvention/"
	c, closeTransport, e := moatMetadataClient(base, socks.Addr().String(), func(tr *http.Transport) {
		tr.TLSClientConfig = api.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	})
	if e != nil {
		t.Fatal(e)
	}
	defer closeTransport()
	list, e := retrieveBridges(context.Background(), c, base)
	if e != nil || len(list) != 1 || list[0] != fixtureBridge {
		t.Fatalf("Moat over PT: %v", e)
	}
	for _, outside := range []string{api.URL + "/not-metadata", "https://example.org/moat/circumvention/settings", base + "settings?extra=1", "http://" + api.Listener.Addr().String() + "/moat/circumvention/settings"} {
		req, _ := http.NewRequest(http.MethodPost, outside, nil)
		if res, e := c.Do(req); e == nil {
			res.Body.Close()
			t.Fatal("metadata transport carried an out-of-scope URL")
		}
	}
	if res, e := c.Get(base + "settings"); e == nil {
		res.Body.Close()
		t.Fatal("metadata transport carried GET")
	}
	if posts.Load() != 1 {
		t.Fatal("wrong official endpoint count")
	}
	untrusted, closeBad, e := moatMetadataClient(base, socks.Addr().String(), nil)
	if e != nil {
		t.Fatal(e)
	}
	defer closeBad()
	if _, e = retrieveBridges(context.Background(), untrusted, base); e == nil {
		t.Fatal("untrusted TLS was accepted")
	}
	closeTransport()
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SOCKS test did not complete")
	}
}

func TestMoatMetadataChildIsShortLived(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell helper")
	}
	root := t.TempDir()
	exe := filepath.Join(root, "lyrebird")
	if e := os.WriteFile(exe, []byte(`#!/bin/sh
if [ "$TOR_PT_MANAGED_TRANSPORT_VER" != 1 ] ||
   [ "$TOR_PT_CLIENT_TRANSPORTS" != meek_lite ] ||
   [ "$TOR_PT_EXIT_ON_STDIN_CLOSE" != 1 ] ||
   [ ! -d "$TOR_PT_STATE_LOCATION" ] ||
   [ -n "$TOR_PT_PROXY" ]; then exit 8; fi
echo "VERSION 1"
echo "CMETHOD meek_lite socks5 127.0.0.1:9810"
echo "CMETHODS DONE"
read finish
`), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("TOR_PT_PROXY", "ignored fixture")
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	s, closePT, e := openMetadataPT(ctx, root, exe)
	if e != nil {
		t.Fatal(e)
	}
	closePT()
	if s != "127.0.0.1:9810" {
		t.Fatal("wrong PT endpoint")
	}
	list, _ := os.ReadDir(root)
	if len(list) != 1 {
		t.Fatal("temporary transport directory not cleaned")
	}
}

func TestMoatHTTPGuardNeverReroutesExplicitRefusal(t *testing.T) {
	for _, tc := range []struct {
		status int
		value  string
	}{
		{http.StatusUnauthorized, `{}`},
		{http.StatusForbidden, `{}`},
		{http.StatusTooManyRequests, `{}`},
		{http.StatusOK, `{"errors":[{"code":"403","detail":"captcha required"}]}`},
		{http.StatusOK, `{"error":"CAPTCHA required"}`},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.value)
		}))
		called := false
		_, e := discoverWebTunnel(context.Background(), func(ctx context.Context) ([]string, error) {
			return retrieveBridges(ctx, srv.Client(), srv.URL+"/")
		}, func(context.Context) ([]string, error) {
			called = true
			return []string{fixtureBridge}, nil
		})
		srv.Close()
		if e == nil || called {
			t.Fatalf("HTTP %d retargeted after refusal", tc.status)
		}
	}
}
