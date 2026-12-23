//go:build windows

package main

import (
	"errors"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

func profileCrypt(b []byte, protect bool) ([]byte, error) {
	if len(b) == 0 || len(b) > 2097152 {
		return nil, errors.New("Некорректное хранилище подписок.")
	}
	src := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var dst windows.DataBlob
	var e error
	if protect {
		e = windows.CryptProtectData(&src, nil, nil, 0, nil, 1, &dst)
	} else {
		e = windows.CryptUnprotectData(&src, nil, nil, 0, nil, 1, &dst)
	}
	runtime.KeepAlive(b)
	if e != nil || dst.Data == nil {
		return nil, errors.New("Не удалось открыть защищённое хранилище Windows.")
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(dst.Data))))
	if dst.Size == 0 || dst.Size > 2097152 {
		return nil, errors.New("Некорректное хранилище подписок.")
	}
	return append([]byte(nil), unsafe.Slice(dst.Data, int(dst.Size))...), nil
}
