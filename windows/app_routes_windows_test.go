//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"net"
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"
)

func TestWindowsLiveProxyClientRoute(t *testing.T) {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	cl, e := net.DialTimeout("tcp4", ln.Addr().String(), time.Second)
	if e != nil {
		t.Fatal(e)
	}
	defer cl.Close()
	peer, e := ln.Accept()
	if e != nil {
		t.Fatal(e)
	}
	defer peer.Close()
	want, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	c, s := peer.RemoteAddr().String(), peer.LocalAddr().String()
	until := time.Now().Add(time.Second)
	for !applicationDirect(c, s, []string{want}) {
		if time.Now().After(until) {
			t.Fatalf("socket owner=%q; want test executable", arOwnerPath(c, s))
		}
		time.Sleep(20 * time.Millisecond)
	}
	if applicationDirect(c, s, nil) || applicationDirect(c, s, []string{`C:\different folder\unit-test.exe`}) {
		t.Fatal("unauthorized application bypass")
	}
}
func TestWindowsRealAppIcon(t *testing.T) {
	p := os.Getenv("SystemRoot") + `\System32\notepad.exe`
	if !arLocalExe(p) {
		t.Skip("Notepad is unavailable on this Windows image")
	}
	uri := arCachedIcon(p)
	s, ok := strings.CutPrefix(uri, "data:image/png;base64,")
	if !ok {
		t.Fatal("no shell icon")
	}
	b, e := base64.StdEncoding.DecodeString(s)
	if e != nil {
		t.Fatal(e)
	}
	im, e := png.Decode(bytes.NewReader(b))
	if e != nil || im.Bounds().Dx() != 32 || im.Bounds().Dy() != 32 {
		t.Fatalf("invalid shell PNG: %v", e)
	}
	var opaque bool
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			_, _, _, a := im.At(x, y).RGBA()
			if a > 0 {
				opaque = true
			}
		}
	}
	if !opaque {
		t.Fatal("invisible icon")
	}
}
func TestWindowsNativeStructSizes(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(arOpenFileName{}) != 152 {
		t.Fatal("OPENFILENAMEW size", unsafe.Sizeof(arOpenFileName{}))
	}
	if unsafe.Sizeof(arBitmapInfo{}) != 40 {
		t.Fatal("BITMAPINFOHEADER ABI")
	}
}
