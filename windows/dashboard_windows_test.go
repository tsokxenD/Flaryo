//go:build windows

package main

import (
	"reflect"
	"runtime"
	"testing"
	"unsafe"
)

func TestDashboardNativeMoveAndClose(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	// The message hook only needs its owner HWND; no WebView runtime or network.
	mod, _, _ := trayGetModule.Call(0)
	class := trayUTF16("STATIC")
	h, _, _ := trayCreateWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x00cf0000, 20, 20, 320, 240, 0, 0, mod, 0)
	if h == 0 {
		t.Skip("no interactive Windows desktop")
	}
	defer dashDestroy.Call(h)
	d := &dashboardWindow{}
	var got []string
	installDashboardHook(h, d, func(s string) { got = append(got, s) })
	if _, ok := dashHooks.Load(h); !ok {
		t.Skip("Win32 common-controls subclass helper not available")
	}

	dashSend.Call(h, dashWMEnterSizeMove, 0, 0)
	dashSend.Call(h, dashWMEnterSizeMove, 0, 0)
	dashSend.Call(h, dashWMExitSizeMove, 0, 0)
	dashSend.Call(h, dashWMExitSizeMove, 0, 0)
	want := []string{"window.emberlaneSetMoving?.(true)", "window.emberlaneSetMoving?.(false)"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("moves should dispatch one JS call per edge: %q", got)
	}
	// A closing window returns to the tray; real Quit allows destruction.
	showDash.Call(h, 4)
	dashSend.Call(h, dashWMClose, 0, 0)
	if _, ok := dashHooks.Load(h); !ok {
		t.Fatal("ordinary close unexpectedly destroyed the dashboard")
	}
	d.finished = true
	dashSend.Call(h, dashWMClose, 0, 0)
	if _, ok := dashHooks.Load(h); ok {
		t.Fatal("real close did not release dashboard subclass")
	}
}
