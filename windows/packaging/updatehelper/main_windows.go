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
	if len(os.Args) != 11 {
		return errors.New("Не подтверждён протокол обновления. Установите исправленную версию Flaryo.")
	}
	runner, e := os.Executable()
	if e != nil {
		return e
	}
	stage, e := updatebundle.CanonicalDir(filepath.Dir(runner))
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
	// The installed helper and the staged runner must be ordinary, identical
	// files. The helper acts only on this installation, never user-supplied
	// executable destinations or a foreign parent.
	helper := filepath.Join(dir, "Flaryo-Updater.exe")
	if !updatebundle.Regular(runner) {
		return errors.New("Некорректный модуль обновления")
	}
	helperSHA, e := updatebundle.DigestFile(helper)
	if e != nil {
		return e
	}
	runnerSHA, e := updatebundle.DigestFile(runner)
	if e != nil || runnerSHA != helperSHA {
		return errors.New("Модуль обновления не совпал с установленным")
	}
	handle, e := strconv.ParseUint(os.Args[9], 10, 64)
	if e != nil || handle == 0 || !updatebundle.ValidDigest(os.Args[10]) {
		return errors.New("Не подтверждён сеанс обновления")
	}
	h := windows.Handle(handle)
	defer windows.CloseHandle(h)
	if e = updatebundle.ConfirmLiveParent(h, uint32(pid), os.Args[8], exe); e != nil {
		return e
	}
	// Verify the full official archive before giving the parent permission to
	// close. At this point every installed file is still untouched.
	b, e := updatebundle.Verify(filepath.Join(stage, "archive.zip"), os.Args[4], size, os.Args[3])
	if e != nil {
		return e
	}
	if e = updatebundle.ConfirmLiveParent(h, uint32(pid), os.Args[8], exe); e != nil {
		return e
	}
	if e = updatebundle.SendHandshake(os.Stdout, updatebundle.HandshakeReady, os.Args[10]); e != nil {
		return e
	}
	commit := make(chan error, 1)
	go func() { commit <- updatebundle.ReceiveHandshake(os.Stdin, updatebundle.HandshakeCommit, os.Args[10]) }()
	timer := time.NewTimer(30 * time.Second)
	defer timer.Stop()
	select {
	case e = <-commit:
		if e != nil {
			return errors.New("Подтверждение от Flaryo не получено; файлы не изменены")
		}
	case <-timer.C:
		return errors.New("Подтверждение от Flaryo просрочено; файлы не изменены")
	}
	// No writes to the installation until the exact, authenticated parent
	// kernel object has been signalled. Do not fall back to an open-by-PID path.
	status, e := windows.WaitForSingleObject(h, 90000)
	if e != nil || status != windows.WAIT_OBJECT_0 {
		return errors.New("Flaryo не закрылся для обновления; файлы не менялись")
	}
	// Revalidate both managed paths after waiting and keep the already verified
	// archive in memory, so a subsequent change on disk cannot substitute it.
	if !updatebundle.Regular(exe) || !updatebundle.Regular(helper) {
		return errors.New("Исходные файлы изменились после ожидания")
	}
	old, e = updatebundle.DigestFile(exe)
	if e != nil || old != os.Args[6] {
		return errors.New("Исходный файл изменился после ожидания")
	}
	currentHelperSHA, e := updatebundle.DigestFile(helper)
	if e != nil || currentHelperSHA != helperSHA {
		return errors.New("Исходный модуль изменился после ожидания")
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
