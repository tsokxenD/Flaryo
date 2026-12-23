package main

import (
	"net/url"
	"strings"
	"time"
)

// Keep only the exact domain, not the path/query. An omnibox may omit https://.
func overlayDomain(raw string, ascii func(string) string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 32768 || strings.ContainsAny(s, "\r\n\t\\") {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Host == "" {
		return ""
	}
	h := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ascii != nil {
		h = ascii(h)
	}
	h, err = hostName(h)
	if err != nil {
		return ""
	}
	return h
}

const (
	ovIdlePoll       = uintptr(180)
	ovBackgroundPoll = uintptr(150)
	ovForegroundPoll = uintptr(90)
)

func ovReadInterval(hover, haveHost bool) time.Duration {
	switch {
	case hover:
		return 240 * time.Millisecond
	case !haveHost:
		return 350 * time.Millisecond
	default:
		return 780 * time.Millisecond
	}
}

// Chromium's fullscreen handler removes both frame styles. Maximized Chrome
// may still fill every monitor pixel (for example when the taskbar auto-hides).
func ovFullscreen(cover bool, style uint32) bool {
	const caption, thickFrame = 0x00c00000, 0x00040000
	return cover && style&(caption|thickFrame) == 0
}

func ovChromeClass(class string) bool {
	return class == "Chrome_WidgetWin_0" || class == "Chrome_WidgetWin_1"
}
