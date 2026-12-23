//go:build windows

package main

import (
	"strings"
	"syscall"
	"unsafe"
)

// Some installers register the game artwork (.ico) or a launcher shortcut,
// not the actual executable. Probe only these named local install locations;
// no shell execution, cross-account or broad drive scan.
func setupKnownPrograms(out map[string]RouteApp) {
	add := func(p, name string) {
		if arLocalExe(p) {
			acMergeInstalled(out, p, name)
		}
	}
	if local := routeLocalAppData(); local != "" {
		add(local+`\Programs\MAX\MAX.exe`, "MAX")
		add(local+`\MAX\MAX.exe`, "MAX")
	}
	var roaming [260]uint16
	if result, _, _ := arFolder.Call(0, 0x1a|0x4000, 0, 0, uintptr(unsafe.Pointer(&roaming[0]))); int32(result) >= 0 {
		if dir := syscall.UTF16ToString(roaming[:]); dir != "" {
			add(dir+`\Telegram Desktop\Telegram.exe`, "Telegram Desktop")
		}
	}
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		for _, view := range []uint32{0x100, 0x200} {
			var key syscall.Handle
			if syscall.RegOpenKeyEx(root, arU(acUninstall+`\Steam App 730`), 0, syscall.KEY_READ|view, &key) != nil {
				continue
			}
			loc, typ := acRegistryString(key, "InstallLocation")
			syscall.RegCloseKey(key)
			if typ == syscall.REG_SZ && loc != "" {
				add(strings.TrimRight(loc, `\`)+`\game\bin\win64\cs2.exe`, "Counter-Strike 2")
			}
		}
	}
}
