//go:build windows

package main

import (
	"emberlane.local/windows/internal/updatebundle"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func dialog(message string) {
	title, _ := syscall.UTF16PtrFromString("Обновление Flaryo")
	msg, _ := syscall.UTF16PtrFromString(message)
	windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x10)
}
func replace(a, b string) error {
	p, e := windows.UTF16PtrFromString(a)
	if e != nil {
		return e
	}
	q, e := windows.UTF16PtrFromString(b)
	if e != nil {
		return e
	}
	return windows.MoveFileEx(p, q, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
func launchApp(exe, root, stage string, resume string) (*exec.Cmd, error) {
	args := []string{"-data-dir", root}
	if stage != "" {
		args = append(args, "-update-health", filepath.Base(stage))
	}
	if resume == "builtin" || resume == "profile" {
		args = append(args, "-resume-update", resume)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = filepath.Dir(exe)
	if e := cmd.Start(); e != nil {
		return nil, e
	}
	return cmd, nil
}
func startApp(exe, root string, resume string) error {
	p, e := launchApp(exe, root, "", resume)
	if e != nil {
		return e
	}
	_ = p.Process.Release()
	return nil
}
func checkLaunch(exe, root, stage, expected string, resume string) error {
	cmd, e := launchApp(exe, root, stage, resume)
	if e != nil {
		return e
	}
	// The new app writes core-ready only after settings, local proxy/dashboard and
	// tray initialized successfully, before attempting to reconnect. If it fails,
	// stop ONLY the child started by this updater and let the caller roll back.
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	limit := time.NewTimer(60 * time.Second)
	defer limit.Stop()
	for {
		select {
		case e := <-done:
			return fmt.Errorf("Новый процесс завершился преждевременно: %v", e)
		case <-ticker.C:
			if file := filepath.Join(stage, "core-ready"); updatebundle.Regular(file) {
				b, e := os.ReadFile(file)
				if e == nil && string(b) == expected {
					return nil
				}
				_ = cmd.Process.Kill()
				<-done
				return errors.New("Новая программа подтвердила другую версию")
			}
		case <-limit.C:
			_ = cmd.Process.Kill()
			<-done
			return errors.New("Новая версия не подтвердила готовность за 60 секунд")
		}
	}
}
func run() error {
	// No installer, elevation, remote arguments, arbitrary replacement names or
	// executable path supplied by the UI. Runner derives the target from its
	// same-volume randomized staging directory.
	if len(os.Args) != 9 {
		return errors.New("Некорректный вызов программы обновления.")
	}
	stage, e := os.Executable()
	if e != nil {
		return e
	}
	stage, e = updatebundle.CanonicalDir(filepath.Dir(stage))
	if e != nil || !strings.HasPrefix(filepath.Base(stage), ".flaryo-update-") {
		return errors.New("Неизвестная папка обновления")
	}
	dir, e := updatebundle.CanonicalDir(filepath.Dir(stage))
	if e != nil {
		return e
	}
	exe := filepath.Join(dir, "Emberlane.exe")
	root, e := updatebundle.CanonicalDir(os.Args[1])
	if e != nil {
		return e
	}
	pid, e := strconv.ParseUint(os.Args[2], 10, 32)
	if e != nil || pid == 0 {
		return errors.New("Некорректный процесс Flaryo")
	}
	size, e := strconv.ParseInt(os.Args[5], 10, 64)
	if e != nil {
		return e
	}
	resume := os.Args[7]
	if resume != "off" && resume != "builtin" && resume != "profile" {
		return errors.New("Неподдерживаемый режим восстановления")
	}
	if !updatebundle.Regular(exe) || !updatebundle.Regular(filepath.Join(dir, "Flaryo-Updater.exe")) {
		return errors.New("Не найдена установленная копия Flaryo")
	}
	old, e := updatebundle.DigestFile(exe)
	if e != nil || old != os.Args[6] {
		return errors.New("Установленная версия изменилась; обновление отменено")
	}
	// Open original process, verify its actual creation time to avoid a reused PID.
	h, e := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if e == nil {
		defer windows.CloseHandle(h)
		var born, dead, k, u windows.Filetime
		var image [4096]uint16
		n := uint32(len(image))
		q, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&image[0])), uintptr(unsafe.Pointer(&n)))
		if q == 0 || !strings.EqualFold(syscall.UTF16ToString(image[:n]), exe) {
			return errors.New("Исходный процесс Flaryo не подтверждён")
		}
		if windows.GetProcessTimes(h, &born, &dead, &k, &u) != nil || strconv.FormatUint(uint64(born.HighDateTime)<<32|uint64(born.LowDateTime), 10) != os.Args[8] {
			return errors.New("Исходный процесс не подтверждён")
		}
		status, e := windows.WaitForSingleObject(h, 90000)
		if e != nil || status != windows.WAIT_OBJECT_0 {
			return errors.New("Flaryo не закрылся для обновления; файлы не менялись")
		}
	} else if !errors.Is(e, windows.ERROR_INVALID_PARAMETER) {
		return errors.New("Не удалось дождаться Flaryo")
	}
	// Ensure old image still matches the original. The parent already checked
	// the outer GitHub digest; verify again before replacing the actual binaries.
	old, e = updatebundle.DigestFile(exe)
	if e != nil || old != os.Args[6] {
		return errors.New("Исходный файл изменился после ожидания")
	}
	b, e := updatebundle.Verify(filepath.Join(stage, "archive.zip"), os.Args[4], size, os.Args[3])
	if e != nil {
		_ = startApp(exe, root, resume)
		return e
	}
	rb, e := updatebundle.Apply(dir, stage, b, replace)
	if e != nil {
		_ = startApp(exe, root, resume)
		return e
	}
	if e = checkLaunch(exe, root, stage, os.Args[3], resume); e != nil {
		if er := rb(); er != nil {
			return fmt.Errorf("Не запустилась новая версия; не удалось откатить: %w", er)
		}
		_ = startApp(exe, root, resume)
		return errors.New("Новая версия не запустилась, прежняя восстановлена")
	}
	_ = os.Remove(filepath.Join(stage, "archive.zip"))
	_ = os.Remove(filepath.Join(stage, "core-ready"))
	// Keep backup until a later explicitly-authorized update; no recursive delete.
	return nil
}
func main() {
	if e := run(); e != nil {
		dialog(e.Error())
		os.Exit(1)
	}
}
