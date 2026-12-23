//go:build windows

package main

import (
	"sync/atomic"
	"syscall"
	"unsafe"
)

// A single local dashboard lives in each Emberlane process.
var dashThemeChoice atomic.Int32 // 0=system, 1=dark, 2=light
var dashBright atomic.Bool

func dashSystemLight() bool {
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, trayUTF16(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`), 0, syscall.KEY_QUERY_VALUE, &key) != nil {
		return true
	}
	defer syscall.RegCloseKey(key)
	n := uint32(4)
	var typ, value uint32
	if syscall.RegQueryValueEx(key, trayUTF16("AppsUseLightTheme"), nil, &typ, (*byte)(unsafe.Pointer(&value)), &n) != nil || typ != syscall.REG_DWORD || n != 4 {
		return true
	}
	return value != 0
}
func refreshDashboardPalette() {
	v := dashThemeChoice.Load()
	dashBright.Store(v == 2 || v == 0 && dashSystemLight())
}
func (d *dashboardWindow) setTheme(theme string) {
	var v int32
	if theme == "dark" {
		v = 1
	} else if theme == "light" {
		v = 2
	}
	dashThemeChoice.Store(v)
	refreshDashboardPalette()
	d.mu.Lock()
	view := d.view
	d.mu.Unlock()
	if view != nil {
		view.Dispatch(func() {
			d.mu.Lock()
			ok := d.view == view && !d.finished
			d.mu.Unlock()
			if ok {
				paintDashboardBeforeShow(uintptr(view.Window()))
			}
		})
	}
}
