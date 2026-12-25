//go:build windows

package main

import (
	"emberlane.local/windows/internal/updatebundle"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func launchBinaryUpdater(runner, root, tag string, a verifiedAsset, old string, resumeMode string) error {
	// Pass an exact kernel process handle to eliminate the old OpenProcess/PID
	// race. The original application stays alive until the runner authenticates
	// and confirms both file identities and the archive, via inherited pipes.
	h, e := updatebundle.InheritableCurrentProcess()
	if e != nil {
		return e
	}
	defer windows.CloseHandle(h)
	born, e := updatebundle.CreationStamp(h)
	if e != nil {
		return e
	}
	token, e := updatebundle.HandshakeToken()
	if e != nil {
		return e
	}
	readyRead, readyWrite, e := os.Pipe()
	if e != nil {
		return e
	}
	defer readyRead.Close()
	defer readyWrite.Close()
	commitRead, commitWrite, e := os.Pipe()
	if e != nil {
		return e
	}
	defer commitRead.Close()
	defer commitWrite.Close()
	cmd := exec.Command(runner, root, strconv.Itoa(os.Getpid()), tag, a.Digest, strconv.FormatInt(a.Size, 10), old, resumeMode, born, strconv.FormatUint(uint64(h), 10), token)
	cmd.Stdin = commitRead
	cmd.Stdout = readyWrite
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(h)}}
	if e = cmd.Start(); e != nil {
		return e
	}
	// Close our copies of the child pipe ends. The child receives only its own
	// pipe ends and the restricted process handle.
	readyWrite.Close()
	commitRead.Close()

	committed := false
	defer func() {
		if !committed {
			// Only the failed helper we just launched; never the user's app or other
			// processes. It cannot replace binaries without the commit frame.
			commitWrite.Close()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		} else {
			_ = cmd.Process.Release()
		}
	}()
	ready := make(chan error, 1)
	go func() { ready <- updatebundle.ReceiveHandshake(readyRead, updatebundle.HandshakeReady, token) }()
	timer := time.NewTimer(25 * time.Second)
	defer timer.Stop()
	select {
	case e = <-ready:
		if e != nil {
			return fmt.Errorf("Модуль не подтвердил обновление: %w", e)
		}
	case <-timer.C:
		return errors.New("Модуль не подтвердил обновление за 25 секунд")
	}
	if e = updatebundle.SendHandshake(commitWrite, updatebundle.HandshakeCommit, token); e != nil {
		return fmt.Errorf("Не удалось подтвердить запуск обновления: %w", e)
	}
	// This writes the entire commit frame before the caller quits. A crash
	// before this point closes the pipe, making the helper fail closed.
	committed = true
	return nil
}
