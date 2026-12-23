//go:build windows

package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"runtime"
	"syscall"
	"unsafe"
)

var inetDLL = windows.NewLazySystemDLL("wininet.dll")
var inetQuery = inetDLL.NewProc("InternetQueryOptionW")
var inetSet = inetDLL.NewProc("InternetSetOptionW")
var winGlobalFree = syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalFree")

type connOption struct {
	id    uint32
	value uintptr
}
type connOptionList struct {
	size              uint32
	connection        *uint16
	count, errorIndex uint32
	options           *connOption
}

func newConnOptions(v *[4]connOption) connOptionList {
	return connOptionList{size: uint32(unsafe.Sizeof(connOptionList{})), count: uint32(len(v)), options: &v[0]}
}
func inetString(p uintptr) string {
	if p == 0 {
		return ""
	}
	// The WinINet query returns an API-owned NUL-terminated UTF16 string.
	u := (*[32768]uint16)(unsafe.Pointer(p))
	n := 0
	for n < len(u) && u[n] != 0 {
		n++
	}
	return syscall.UTF16ToString(u[:n])
}
func readSystemProxy() (systemProxyConfig, error) {
	vals := [4]connOption{{id: 1}, {id: 2}, {id: 3}, {id: 4}}
	l := newConnOptions(&vals)
	size := l.size
	r, _, _ := inetQuery.Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(&vals)
	if r == 0 {
		return systemProxyConfig{}, errors.New("Windows не позволил прочитать настройки прокси.")
	}
	for idx := 1; idx < 4; idx++ {
		if vals[idx].value != 0 {
			defer winGlobalFree.Call(vals[idx].value)
		}
	}
	return systemProxyConfig{uint32(vals[0].value), inetString(vals[1].value), inetString(vals[2].value), inetString(vals[3].value)}, nil
}
func writeSystemProxy(s systemProxyConfig) error {
	p, e := syscall.UTF16PtrFromString(s.Server)
	if e != nil {
		return e
	}
	b, e := syscall.UTF16PtrFromString(s.Bypass)
	if e != nil {
		return e
	}
	a, e := syscall.UTF16PtrFromString(s.AutoURL)
	if e != nil {
		return e
	}
	vals := [4]connOption{{1, uintptr(s.Flags)}, {2, uintptr(unsafe.Pointer(p))}, {3, uintptr(unsafe.Pointer(b))}, {4, uintptr(unsafe.Pointer(a))}}
	l := newConnOptions(&vals)
	ok, _, _ := inetSet.Call(0, 75, uintptr(unsafe.Pointer(&l)), uintptr(l.size))
	runtime.KeepAlive(p)
	runtime.KeepAlive(b)
	runtime.KeepAlive(a)
	runtime.KeepAlive(&vals)
	if ok == 0 {
		return errors.New("Windows не позволил изменить системный прокси.")
	}
	inetSet.Call(0, 39, 0, 0) // INTERNET_OPTION_SETTINGS_CHANGED
	inetSet.Call(0, 37, 0, 0) // INTERNET_OPTION_REFRESH
	return nil
}
