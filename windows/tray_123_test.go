package main

import (
	"encoding/binary"
	"errors"
	"os"
	"testing"
)

func TestTrayDispatchAndAccessibilityFallback(t *testing.T) {
	log := ""
	action := func(id uintptr, enabled, old bool) error {
		return trayPerform(id, old, enabled, func() { log += "O" }, func() { log += "T" }, func() { log += "Q" }, func(v bool) error {
			if v {
				log += "+"
			} else {
				log += "-"
			}
			return nil
		})
	}
	for _, x := range []struct {
		id             uintptr
		available, old bool
	}{{0, true, false}, {trayActionOpen, true, false}, {trayActionConnect, true, false}, {trayActionStartup, true, false}, {trayActionStartup, true, true}, {trayActionStartup, false, false}, {trayActionQuit, true, false}} {
		_ = action(x.id, x.available, x.old)
	}
	if log != "OT+-Q" {
		t.Fatal(log)
	}
	e := errors.New("denied")
	if trayPerform(trayActionStartup, false, true, nil, nil, nil, func(bool) error { return e }) != e {
		t.Fatal("lost registry error")
	}
	if trayColors(true) == trayColors(false) || trayColors(false).accent == trayColors(false).bg {
		t.Fatal("missing per-theme palette")
	}
}
func TestTrayIconsAtPhysicalScales(t *testing.T) {
	b, e := os.ReadFile("assets/emberlane.ico")
	if e != nil {
		t.Fatal(e)
	}
	for _, dpi := range []int32{96, 120, 144, 192, 240, 288} {
		s := int(trayDip(16, dpi))
		frame := trayIconFrame(b, s)
		if len(frame) < 24 || int(binary.BigEndian.Uint32(frame[16:20])) != s || int(binary.BigEndian.Uint32(frame[20:24])) != s {
			t.Fatal("missing native icon at", dpi, s)
		}
		for _, id := range []uintptr{trayActionOpen, trayActionConnect, trayActionStartup, trayActionQuit} {
			p := trayColors(true)
			glyph := trayGlyph(id, 18, p.accent, p.bg, false)
			if len(glyph) != 324 {
				t.Fatal(id)
			}
			distinct := map[uint32]bool{}
			for _, x := range glyph {
				distinct[x] = true
			}
			if len(distinct) < 3 {
				t.Fatalf("empty/aliased glyph %d", id)
			}
		}
	}
}

func TestTrayConnectionToggleState(t *testing.T) {
	for _, a := range []bool{false, true} {
		for _, b := range []bool{false, true} {
			for _, c := range []bool{false, true} {
				if got := trayCanDisconnect(a, b, c); got != (a || b && c) {
					t.Fatal(a, b, c, got)
				}
			}
		}
	}
}

func TestTrayStateBadges(t *testing.T) {
	for _, c := range []struct {
		a, b bool
		s    string
		want uint32
	}{{false, false, "off", 0}, {true, false, "connecting", 1}, {true, false, "ready", 1}, {true, true, "ready", 2}, {false, true, "failed", 0}} {
		if n := trayVisualState(c.a, c.b, c.s); n != c.want {
			t.Fatal(c, n)
		}
	}
	for _, size := range []int{16, 24, 32, 48, 64, 256} {
		seen := map[string]bool{}
		for _, name := range []string{"emberlane", "tray-off", "tray-starting", "tray-on"} {
			b, e := os.ReadFile("assets/" + name + ".ico")
			if e != nil {
				t.Fatal(e)
			}
			frame := trayIconFrame(b, size)
			if len(frame) < 100 || seen[string(frame)] {
				t.Fatalf("missing or duplicate %d:%s", size, name)
			}
			seen[string(frame)] = true
		}
	}
}
