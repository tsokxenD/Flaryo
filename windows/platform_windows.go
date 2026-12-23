//go:build windows

package main

import (
	"crypto/sha256"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

func prepareChild(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var makeJob = kernel32.NewProc("CreateJobObjectW")
var configureJob = kernel32.NewProc("SetInformationJobObject")
var assignJob = kernel32.NewProc("AssignProcessToJobObject")
var openProcess = kernel32.NewProc("OpenProcess")
var messageBox = syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")

type jobBasic struct {
	PerProcess, PerJob int64
	Flags              uint32
	Min, Max           uintptr
	Active             uint32
	Affinity           uintptr
	Priority, Class    uint32
}
type jobExtended struct {
	Basic                              jobBasic
	Counters                           [6]uint64
	Process, Job, PeakProcess, PeakJob uintptr
}

func watchChild(cmd *exec.Cmd) func() {
	if cmd.Process == nil {
		return func() {}
	}
	job, _, _ := makeJob.Call(0, 0)
	if job == 0 {
		return func() { _ = cmd.Process.Kill() }
	}
	var limits jobExtended
	limits.Basic.Flags = 0x2000
	ok, _, _ := configureJob.Call(job, 9, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits))
	if ok == 0 {
		syscall.CloseHandle(syscall.Handle(job))
		return func() { _ = cmd.Process.Kill() }
	}
	p, _, _ := openProcess.Call(0x101, 0, uintptr(cmd.Process.Pid))
	if p == 0 {
		syscall.CloseHandle(syscall.Handle(job))
		return func() { _ = cmd.Process.Kill() }
	}
	ok, _, _ = assignJob.Call(job, p)
	syscall.CloseHandle(syscall.Handle(p))
	if ok == 0 {
		syscall.CloseHandle(syscall.Handle(job))
		return func() { _ = cmd.Process.Kill() }
	}
	return func() { syscall.CloseHandle(syscall.Handle(job)) }
}
func alert(s string) {
	msg, _ := syscall.UTF16PtrFromString(s)
	title, _ := syscall.UTF16PtrFromString("Emberlane")
	messageBox.Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x10)
}

var makeMutex = kernel32.NewProc("CreateMutexW")

func instanceLock(root string, qa bool) (func(), error) {
	if qa {
		return func() {}, nil
	}
	k := sha256.Sum256([]byte(strings.ToLower(root)))
	name, _ := syscall.UTF16PtrFromString(fmt.Sprintf("Local\\Emberlane-%x", k[:12]))
	h, _, err := makeMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return nil, fmt.Errorf("Не удалось запустить Emberlane: %v", err)
	}
	if err == syscall.Errno(183) {
		syscall.CloseHandle(syscall.Handle(h))
		return nil, fmt.Errorf("Emberlane уже запущен. Открой его значком в области уведомлений Windows.")
	}
	return func() { syscall.CloseHandle(syscall.Handle(h)) }, nil
}
