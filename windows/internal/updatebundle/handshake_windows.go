//go:build windows

package updatebundle

import (
	"errors"
	"os"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func CreationStamp(h windows.Handle) (string, error) {
	var born, end, kernel, user windows.Filetime
	if e := windows.GetProcessTimes(h, &born, &end, &kernel, &user); e != nil {
		return "", e
	}
	return strconv.FormatUint(uint64(born.HighDateTime)<<32|uint64(born.LowDateTime), 10), nil
}

// The child receives this exact kernel object from its parent. It never opens
// a PID after the old process has started to exit, and PID recycling cannot
// change which process the handle addresses.
func InheritableCurrentProcess() (windows.Handle, error) {
	var h windows.Handle
	self := windows.CurrentProcess()
	e := windows.DuplicateHandle(self, self, self, &h, windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, true, 0)
	return h, e
}

func ConfirmLiveParent(h windows.Handle, pid uint32, stamp, exe string) error {
	if h == 0 || h == windows.InvalidHandle || pid == 0 || !Regular(exe) {
		return errors.New("Некорректный процесс Flaryo")
	}
	kernel := windows.NewLazySystemDLL("kernel32.dll")
	actual, _, _ := kernel.NewProc("GetProcessId").Call(uintptr(h))
	if uint32(actual) != pid {
		return errors.New("Исходный PID Flaryo не подтверждён")
	}
	status, e := windows.WaitForSingleObject(h, 0)
	if e != nil || status != uint32(windows.WAIT_TIMEOUT) {
		return errors.New("Исходная программа закрылась до подтверждения обновления")
	}
	born, e := CreationStamp(h)
	if e != nil || born != stamp {
		return errors.New("Время запуска Flaryo не подтверждено")
	}
	// Allow honest Windows casing/8.3 aliases only when the OS proves both
	// spellings identify the same file. Do not accept a merely similar path.
	var image [32768]uint16
	n := uint32(len(image))
	q, _, _ := kernel.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&image[0])), uintptr(unsafe.Pointer(&n)))
	if q == 0 || n == 0 || n >= uint32(len(image)) {
		return errors.New("Не удалось прочитать образ работающего Flaryo")
	}
	actualPath := syscall.UTF16ToString(image[:n])
	target, te := os.Stat(exe)
	proc, pe := os.Stat(actualPath)
	if te != nil || pe != nil || !target.Mode().IsRegular() || !proc.Mode().IsRegular() || !os.SameFile(target, proc) {
		return errors.New("Исходный файл процесса Flaryo не подтверждён")
	}
	// Re-check after the potentially slower file identity queries.
	status, e = windows.WaitForSingleObject(h, 0)
	if e != nil || status != uint32(windows.WAIT_TIMEOUT) {
		return errors.New("Исходная программа закрылась до подтверждения обновления")
	}
	return nil
}
