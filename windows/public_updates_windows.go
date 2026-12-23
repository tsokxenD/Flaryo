//go:build windows

package main

import (
	"errors"
	"syscall"
	"unsafe"
)

var publicStartURL = syscall.NewLazyDLL(arSysPath + `\shell32.dll`).NewProc("ShellExecuteW")

func openPublicRelease(u string) error {
	p := publicStartURL
	if e := p.Find(); e != nil {
		return e
	}
	v, _, _ := p.Call(0, uintptr(unsafe.Pointer(arU("open"))), uintptr(unsafe.Pointer(arU(u))), 0, 0, 1)
	if v <= 32 {
		return errors.New("Не удалось открыть страницу выпуска.")
	}
	return nil
}
