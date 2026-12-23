// The Common Item Dialog is the same Explorer-style folder picker used by modern
// Windows apps (Win10/11). Called on the owner window's STA message loop after
// the WebView2 RPC callback returns; nested COM UI is not opened during a callback.
package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var clsOpen = windows.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
var iidOpen = windows.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
var iidItem = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}

type shellInterface struct{ vt *[27]uintptr }

func (s *shellInterface) release() { syscall.SyscallN(s.vt[2], uintptr(unsafe.Pointer(s))) }
func failed(hr uintptr) bool       { return int32(hr) < 0 }
func browse(hwnd uintptr, current string) (string, error) {
	var dlg *shellInterface
	hr, _, _ := ole.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsOpen)), 0, 1, uintptr(unsafe.Pointer(&iidOpen)), uintptr(unsafe.Pointer(&dlg)))
	if failed(hr) || dlg == nil {
		return "", errors.New("Не удалось открыть современное окно выбора папки Windows.")
	}
	defer dlg.release()
	this := uintptr(unsafe.Pointer(dlg))
	var flags uint32
	hr, _, _ = syscall.SyscallN(dlg.vt[10], this, uintptr(unsafe.Pointer(&flags)))
	if failed(hr) {
		return "", errors.New("Не удалось прочитать параметры выбора папки.")
	}
	const pickFolders = 0x20
	const forceFS = 0x40
	const pathExists = 0x800
	const dontAddRecent = 0x02000000
	const keepCWD = 8
	flags = (flags &^ 0x200) | pickFolders | forceFS | pathExists | dontAddRecent | keepCWD
	hr, _, _ = syscall.SyscallN(dlg.vt[9], this, uintptr(flags))
	if failed(hr) {
		return "", errors.New("Не удалось включить режим выбора папок.")
	}
	title := u("Выберите расположение для Flaryo")
	button := u("Выбрать папку")
	syscall.SyscallN(dlg.vt[17], this, uintptr(unsafe.Pointer(title)))
	syscall.SyscallN(dlg.vt[18], this, uintptr(unsafe.Pointer(button)))
	runtime.KeepAlive(title)
	runtime.KeepAlive(button)
	for at := current; ; at = filepath.Dir(at) {
		if st, e := os.Stat(at); e == nil && st.IsDir() {
			var init *shellInterface
			w := u(at)
			r, _, _ := shel.NewProc("SHCreateItemFromParsingName").Call(uintptr(unsafe.Pointer(w)), 0, uintptr(unsafe.Pointer(&iidItem)), uintptr(unsafe.Pointer(&init)))
			runtime.KeepAlive(w)
			if !failed(r) && init != nil {
				syscall.SyscallN(dlg.vt[12], this, uintptr(unsafe.Pointer(init)))
				init.release()
			}
			break
		}
		if at == filepath.Dir(at) {
			break
		}
	}
	hr, _, _ = syscall.SyscallN(dlg.vt[3], this, hwnd)
	if uint32(hr) == 0x800704c7 {
		return "", nil
	}
	if failed(hr) {
		return "", errors.New("Проводник не смог открыть окно выбора папки.")
	}
	var result *shellInterface
	hr, _, _ = syscall.SyscallN(dlg.vt[20], this, uintptr(unsafe.Pointer(&result)))
	if failed(hr) || result == nil {
		return "", errors.New("Не удалось получить выбранную папку.")
	}
	defer result.release()
	var ptr *uint16
	hr, _, _ = syscall.SyscallN(result.vt[5], uintptr(unsafe.Pointer(result)), 0x80058000, uintptr(unsafe.Pointer(&ptr)))
	if failed(hr) || ptr == nil {
		return "", errors.New("Выберите обычную папку на локальном диске.")
	}
	defer ole.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(ptr)))
	s := windows.UTF16PtrToString(ptr)
	if s == "" {
		return "", errors.New("Выбранная папка недоступна.")
	}
	if !strings.EqualFold(filepath.Base(s), "Flaryo") {
		s = filepath.Join(s, "Flaryo")
	}
	return s, nil
}
