//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"net/netip"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

func arOwnerPID(remote, local string) uint32 {
	c, e := netip.ParseAddrPort(remote)
	if e != nil {
		return 0
	}
	s, e := netip.ParseAddrPort(local)
	if e != nil {
		return 0
	}
	c = netip.AddrPortFrom(c.Addr().Unmap(), c.Port())
	s = netip.AddrPortFrom(s.Addr().Unmap(), s.Port())
	if !c.Addr().IsLoopback() || !s.Addr().IsLoopback() || c == s {
		return 0
	}
	// No process is assumed from a basename, UI focus, or server row.
	for _, family := range []uintptr{2, 23} {
		if family == 2 && (!c.Addr().Is4() || !s.Addr().Is4()) {
			continue
		}
		size := uint32(16 * 1024)
		for i := 0; i < 4; i++ {
			if size < 4 || size > 32*1024*1024 {
				return 0
			}
			table := make([]byte, int(size))
			r, _, _ := arGetTable.Call(uintptr(unsafe.Pointer(&table[0])), uintptr(unsafe.Pointer(&size)), 0, family, 5, 0)
			if r == 122 {
				continue
			}
			if r != 0 || int(size) > len(table) {
				break
			}
			var id uint32
			if family == 2 {
				id = appClientPID(table[:size], c, s)
			} else {
				id = appClientPID6(table[:size], c, s)
			}
			if id != 0 {
				return id
			}
			break
		}
	}
	return 0
}
func verifiedAppFile(x, y string) bool {
	if !strings.EqualFold(x, y) || !arLocalExe(x) || !arLocalExe(y) {
		return false
	}
	if x == y {
		return true
	}
	a, ae := os.Stat(x)
	b, be := os.Stat(y)
	return ae == nil && be == nil && os.SameFile(a, b)
}
func bundledRendererDirect(pid uint32, owner string, allow []string) bool {
	eligible := false
	for _, p := range allow {
		if embeddedHelper(owner, p) {
			eligible = true
			break
		}
	}
	if !eligible || !arLocalExe(owner) {
		return false
	}
	snap, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return false
	}
	defer windows.CloseHandle(snap)
	parents := make(map[uint32]uint32)
	p := windows.ProcessEntry32{}
	p.Size = uint32(unsafe.Sizeof(p))
	for err := windows.Process32First(snap, &p); err == nil; err = windows.Process32Next(snap, &p) {
		parents[p.ProcessID] = p.ParentProcessID
		if len(parents) > 65536 {
			return false
		}
	}
	cache := map[uint32]ownerProcess{}
	lookup := func(id uint32) (ownerProcess, bool) {
		if v, ok := cache[id]; ok {
			return v, true
		}
		pp, inSnapshot := parents[id]
		if !inSnapshot {
			return ownerProcess{}, false
		}
		h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
		if e != nil {
			return ownerProcess{}, false
		}
		defer windows.CloseHandle(h)
		var birth, end, k, u windows.Filetime
		var buf [4096]uint16
		n := uint32(len(buf))
		r, _, _ := arImageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
		if r == 0 || n == 0 || n >= uint32(len(buf)) || windows.GetProcessTimes(h, &birth, &end, &k, &u) != nil || end.HighDateTime != 0 || end.LowDateTime != 0 {
			return ownerProcess{}, false
		}
		path := syscall.UTF16ToString(buf[:n])
		if !arLocalExe(path) {
			return ownerProcess{}, false
		}
		v := ownerProcess{path, pp, uint64(birth.HighDateTime)<<32 | uint64(birth.LowDateTime)}
		cache[id] = v
		return v, true
	}
	return scopedRenderer(pid, owner, allow, lookup, verifiedAppFile)
}
