//go:build windows

package main

import (
	"sync/atomic"
	"syscall"
	"unsafe"
)

// A single local dashboard lives in each Flaryo process.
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
	dashBright.Store(v == 2 || v == 4 || v == 0 && dashSystemLight())
}
func setDashboardPalette(theme string) {
	v := map[string]int32{"dark": 1, "light": 2, "graphite": 3, "fog": 4, "midnight": 5, "terminal": 6}[theme]
	dashThemeChoice.Store(v)
	refreshDashboardPalette()
}
func (d *nativeDashboard) setTheme(theme string) {
	setDashboardPalette(theme)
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

// Custom colors are only used for the newly added themes. Original dark/light
// take the original DWM and tray palette code paths unchanged.
func chosenPalette() (trayPalette, bool) {
	rgb := func(v uint32) trayRGB { return trayRGB{byte(v >> 16), byte(v >> 8), byte(v)} }
	var vals [6]uint32
	switch dashThemeChoice.Load() {
	case 3:
		vals = [6]uint32{0x1a1c1e, 0xedeeec, 0xa3a6aa, 0x332b29, 0xeaa77e, 0x81878e}
	case 4:
		vals = [6]uint32{0xdeddd7, 0x30342f, 0x565c55, 0xded2c4, 0x9a593e, 0x747b70}
	case 5:
		vals = [6]uint32{0x182437, 0xedf4ff, 0xb0c3da, 0x223551, 0x8ab4ff, 0x879cb8}
	case 6:
		vals = [6]uint32{0x111a14, 0xd7f6df, 0x8fbd9c, 0x1b3021, 0x7deca0, 0x71997c}
	default:
		return trayPalette{}, false
	}
	return trayPalette{rgb(vals[0]), rgb(vals[1]), rgb(vals[2]), rgb(vals[3]), rgb(vals[4]), rgb(vals[5])}, true
}
func dashboardTrayPalette(systemLight bool) trayPalette {
	if p, ok := chosenPalette(); ok {
		return p
	}
	switch dashThemeChoice.Load() {
	case 1:
		return trayColors(false)
	case 2:
		return trayColors(true)
	}
	return trayColors(systemLight)
}
