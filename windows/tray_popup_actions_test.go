package main

import (
	"errors"
	"testing"
)

func TestTrayPanelToggleTwiceWithoutClosing(t *testing.T) {
	open := true
	connected, startup := false, false
	calls := ""
	run := func(cmd uintptr) {
		if !open {
			t.Fatal("expected the original window still open")
		}
		trPanelAction(cmd, func() { connected = !connected; calls += "c" }, func() { startup = !startup; calls += "s" }, func() { open = false; calls += "x" }, func() { calls += "o" }, func() { calls += "q" })
	}
	for _, cmd := range []uintptr{trayActionConnect, trayActionStartup, trayActionConnect, trayActionStartup} {
		run(cmd)
	}
	if !open || connected || startup || calls != "cscs" {
		t.Fatal(open, connected, startup, calls)
	}
	run(trayActionOpen)
	if open || calls != "cscsxo" {
		t.Fatal(open, calls)
	}
	open = true
	run(trayActionQuit)
	if open || calls != "cscsxoxq" {
		t.Fatal(open, calls)
	}
}
func TestTrayPanelReportsWorkBeforeActualConnection(t *testing.T) {
	for _, v := range []struct {
		now, busy, before bool
		label             string
	}{
		{false, false, false, "Подключить"}, {false, true, false, "Подключение…"}, {true, false, false, "Отключить"}, {true, true, true, "Отключение…"}, {false, false, true, "Подключить"},
	} {
		if out := trPanelConnection(v.now, v.busy, v.before); out != v.label {
			t.Fatal(out)
		}
	}
}
func TestTrayPanelReadback(t *testing.T) {
	deny := errors.New("denied")
	state := true
	r := func() (bool, error) { return state, nil }
	w := func(v bool) error { state = v; return nil }
	if got, e := trApplyStartup(false, r, w); got || e != nil || state {
		t.Fatal("used stale checkbox", got, e)
	}
	if got, e := trApplyStartup(false, r, w); !got || e != nil || !state {
		t.Fatal(got, e)
	}
	if got, e := trApplyStartup(true, r, func(bool) error { return deny }); !got || e != deny {
		t.Fatal("unchecked on a failed write")
	}
	n := 0
	if got, e := trApplyStartup(false, func() (bool, error) {
		n++
		if n == 1 {
			return false, nil
		}
		return true, deny
	}, w); got || e != deny {
		t.Fatal("readback failed but rendered successful toggle")
	}
	write := false
	if got, e := trApplyStartup(true, func() (bool, error) { return false, deny }, func(bool) error { write = true; return nil }); write || !got || e != deny {
		t.Fatal("wrote despite missing permission")
	}
}
func TestTrayPanelDismissesOnlyExplicitCloseOrActivationLoss(t *testing.T) {
	for _, c := range []struct {
		m    uint32
		w    uintptr
		want bool
	}{{6, 0, true}, {6, 1, false}, {6, 2, false}, {0x0111, trayActionConnect, false}, {0x0111, trayActionStartup, false}, {0x10, 0, true}, {0x1f, 0, true}, {0x202, 0, false}} {
		if trPanelShouldDismiss(c.m, c.w) != c.want {
			t.Fatalf("%#x %#x", c.m, c.w)
		}
	}
}
