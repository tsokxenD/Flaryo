//go:build windows && amd64

package main

import (
	"os"
	"runtime"
	"testing"
	"time"
)

func TestWindowsChromeUIAFactory(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if v, _, _ := ovInitCOM.Call(0, 0); int32(v) < 0 {
		t.Fatalf("COM HRESULT %x", uint32(v))
	}
	defer ovFreeCOM.Call()
	r := newOvReader()
	defer r.close()
	if r.automation == nil || r.condition == nil || r.walker == nil {
		t.Fatal("UI Automation service, class filter or tree walker unavailable")
	}
	// Optional opt-in Windows smoke on unmodified Chrome. Nothing is written or logged.
	want := os.Getenv("EMBERLANE_TEST_CHROME_HOST")
	if want == "" {
		return
	}
	until := time.Now().Add(18 * time.Second)
	for time.Now().Before(until) {
		w, pid := ovForegroundChrome()
		if w != 0 && r.domain(w, pid) == want {
			return
		}
		time.Sleep(300 * time.Millisecond)
	}
	t.Fatal("could not read the expected domain in the foreground Chrome toolbar")
}
