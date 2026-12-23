//go:build windows && amd64

package main

import (
	"os"
	"testing"
	"time"
	"unsafe"
)

// Run in a Windows desktop with a regular (not fullscreen) Chrome window
// already foreground. No tab is opened, no browser flags or settings change,
// and the overlay callbacks are test-only.
func TestWindowsChromeOverlayIsActuallyVisible(t *testing.T) {
	if os.Getenv("EMBERLANE_QA_FOREGROUND_CHROME") != "1" {
		t.Skip("requires an interactive Windows desktop with Chrome foreground")
	}
	target, pid := ovForegroundChrome()
	if target == 0 || pid == 0 {
		t.Fatal("make an ordinary Chrome window the foreground window")
	}
	find := ovUser.NewProc("FindWindowW")
	class := trayUTF16("EmberlaneChromeRouteControl")
	stop := startChromeOverlay(func() bool { return true }, func(string) bool { return false }, func(string) (bool, error) { return false, nil })
	defer stop()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		h, _, _ := find.Call(uintptr(unsafe.Pointer(class)), 0)
		if h != 0 {
			v, _, _ := ovVisible.Call(h)
			if v != 0 {
				var a, b ovRect
				ra, _, _ := ovOuter.Call(target, uintptr(unsafe.Pointer(&a)))
				rb, _, _ := ovOuter.Call(h, uintptr(unsafe.Pointer(&b)))
				if ra != 0 && rb != 0 && max(a.Left, b.Left) < min(a.Right, b.Right) && max(a.Top, b.Top) < min(a.Bottom, b.Bottom) {
					if fg, _, _ := ovFG.Call(); fg != target {
						t.Fatal("overlay took focus from Chrome")
					}
					return
				}
			}
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatal("a visible overlay did not appear inside foreground Chrome")
}
