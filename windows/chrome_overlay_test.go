package main

import (
	"testing"
	"time"
)

func TestOverlayDomain(t *testing.T) {
	for in, want := range map[string]string{
		"HTTPS://EXAMPLE.org:443/deep/path?q=x#here": "example.org",
		"news.Example.org/path?topic=e":              "news.example.org",
		"https://www.example.org/":                   "www.example.org", "http://example.org:8080/path": "example.org",
		"chrome://settings/privacy": "", "chrome-extension://abc/": "", "file:///c:/Users/test": "",
		"view-source:https://good.example/": "", "about:blank": "", "javascript:alert(1)": "",
		"data:text/html,x.y": "", "search words here": "", "http://127.0.0.1/": "",
		"https://local.home.arpa/": "", "http://my.localhost": "", "example.org@spoof.net": "",
		"https://example.org/\nspoof.test": "", "https://x.example\\@evil.test": "",
		"http://name:pass@example.org/": "", "http://[::1]/": "", "https://a.example./path": "a.example",
	} {
		if got := overlayDomain(in, nil); got != want {
			t.Errorf("%q got %q; want %q", in, got, want)
		}
	}
}

func TestOverlayPollBudget(t *testing.T) {
	hover := ovReadInterval(true, true)
	idle := ovReadInterval(false, true)
	missing := ovReadInterval(false, false)
	if !(hover < missing && missing < idle && idle < 5*time.Second) {
		t.Errorf("expected responsive hover, quick acquisition, slower background checks; got %s, %s, %s", hover, missing, idle)
	}
	if !(ovForegroundPoll < ovBackgroundPoll && ovBackgroundPoll < ovIdlePoll) {
		t.Fatal("an inactive overlay must schedule fewer checks than the foreground control")
	}
}

func TestOverlayFullscreenRequiresNoNativeFrame(t *testing.T) {
	for _, tc := range []struct {
		cover bool
		style uint32
		full  bool
	}{
		{true, 0x00cf0000, false}, // maximized Chrome with the taskbar hidden
		{true, 0x00040000, false}, // custom frame with resizable border
		{true, 0x80000000, true},  // actual borderless fullscreen
		{false, 0x80000000, false},
	} {
		if got := ovFullscreen(tc.cover, tc.style); got != tc.full {
			t.Errorf("cover=%v, style=%08x: %v want %v", tc.cover, tc.style, got, tc.full)
		}
	}
}

func TestChromeClassAcceptsOnlyNativeChromeCandidates(t *testing.T) {
	for _, c := range []string{"Chrome_WidgetWin_0", "Chrome_WidgetWin_1"} {
		if !ovChromeClass(c) {
			t.Fatalf("rejected %q", c)
		}
	}
	for _, c := range []string{"", "Chrome_RenderWidgetHostHWND", "Chrome_WidgetWin_10", "ApplicationFrameWindow"} {
		if ovChromeClass(c) {
			t.Fatalf("accepted %q", c)
		}
	}
}
