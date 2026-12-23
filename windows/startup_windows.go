//go:build windows

package main

import (
	"errors"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const startupKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const startupName = "Emberlane.Desktop"

var (
	startupDLL         = syscall.NewLazyDLL("advapi32.dll")
	startupCreateKey   = startupDLL.NewProc("RegCreateKeyExW")
	startupSetValue    = startupDLL.NewProc("RegSetValueExW")
	startupDeleteValue = startupDLL.NewProc("RegDeleteValueW")
)

func startupRead(handle syscall.Handle) (string, bool, error) {
	var value [262]uint16
	n := uint32(len(value) * 2)
	var typ uint32
	err := syscall.RegQueryValueEx(handle, trayUTF16(startupName), nil, &typ, (*byte)(unsafe.Pointer(&value[0])), &n)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if typ != syscall.REG_SZ || n < 4 || n%2 != 0 || n > uint32(len(value)*2) || value[n/2-1] != 0 {
		return "", false, errors.New("Нераспознанная запись автозапуска Emberlane")
	}
	actual := syscall.UTF16ToString(value[:n/2])
	if len(actual) < 2 || actual[0] != '"' || actual[len(actual)-1] != '"' {
		return "", false, errors.New("Не изменяю запись автозапуска неизвестного формата")
	}
	checked, err := trayStartupCommand(actual[1 : len(actual)-1])
	if err != nil || checked != actual {
		return "", false, errors.New("Не изменяю неизвестную запись автозапуска")
	}
	exe, e := os.Executable()
	if e != nil {
		return "", false, e
	}
	own, e := trayStartupCommand(exe)
	if e != nil || !strings.EqualFold(actual, own) {
		return "", false, errors.New("Автозапуск настроен другой копией Emberlane. Измени его в той копии")
	}
	return actual, true, nil
}

func startupEnabled() (bool, error) {
	var handle syscall.Handle
	err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, trayUTF16(startupKey), 0, syscall.KEY_QUERY_VALUE, &handle)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer syscall.RegCloseKey(handle)
	_, present, err := startupRead(handle)
	return present, err
}

func setStartup(enabled bool) error {
	var handle syscall.Handle
	flags := uint32(syscall.KEY_SET_VALUE | syscall.KEY_QUERY_VALUE)
	err := syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, trayUTF16(startupKey), 0, flags, &handle)
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		if !enabled {
			return nil
		}
		// A fresh per-user profile can have no Run key yet. Create precisely
		// that standard key only on an explicit enable and never request elevation.
		var disposition uint32
		rc, _, _ := startupCreateKey.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(trayUTF16(startupKey))), 0, 0, 0, uintptr(flags), 0, uintptr(unsafe.Pointer(&handle)), uintptr(unsafe.Pointer(&disposition)))
		if rc != 0 {
			return syscall.Errno(rc)
		}
		err = nil
	}
	if err != nil {
		return err
	}
	defer syscall.RegCloseKey(handle)
	old, present, err := startupRead(handle)
	if err != nil {
		return err
	}
	if !enabled {
		if !present {
			return nil
		}
		ret, _, _ := startupDeleteValue.Call(uintptr(handle), uintptr(unsafe.Pointer(trayUTF16(startupName))))
		if ret != 0 && syscall.Errno(ret) != syscall.ERROR_FILE_NOT_FOUND {
			return syscall.Errno(ret)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	command, err := trayStartupCommand(exe)
	if err != nil {
		return err
	}
	if present && strings.EqualFold(old, command) {
		return nil
	}
	if present {
		return errors.New("Другая копия Emberlane уже в автозапуске. Сначала выключи старую запись")
	}
	value, err := syscall.UTF16FromString(command)
	if err != nil {
		return err
	}
	ret, _, _ := startupSetValue.Call(uintptr(handle), uintptr(unsafe.Pointer(trayUTF16(startupName))), 0, syscall.REG_SZ,
		uintptr(unsafe.Pointer(&value[0])), uintptr(len(value)*2))
	if ret != 0 {
		return syscall.Errno(ret)
	}
	return nil
}
