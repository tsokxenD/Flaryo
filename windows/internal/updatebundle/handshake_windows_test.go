//go:build windows

package updatebundle

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// Native Windows integration test; delays the child before checking the
// inherited parent process handle. Verifies exact PID, lifetime and file identity.
func TestInheritedLiveParentProtocol(t *testing.T) {
	if os.Getenv("FLARYO_HANDSHAKE_TEST_CHILD") == "1" {
		args := os.Args[len(os.Args)-5:]
		raw, e := strconv.ParseUint(args[0], 10, 64)
		if e != nil {
			os.Exit(10)
		}
		h := windows.Handle(raw)
		defer windows.CloseHandle(h)
		pid, e := strconv.ParseUint(args[1], 10, 32)
		if e != nil {
			os.Exit(11)
		}
		time.Sleep(350 * time.Millisecond)
		if ConfirmLiveParent(h, uint32(pid)+1, args[2], args[3]) == nil {
			os.Exit(12)
		}
		if ConfirmLiveParent(h, uint32(pid), args[2]+"0", args[3]) == nil {
			os.Exit(13)
		}
		if ConfirmLiveParent(h, uint32(pid), args[2], filepath.Join(filepath.Dir(args[3]), "not-parent.exe")) == nil {
			os.Exit(14)
		}
		if e := ConfirmLiveParent(h, uint32(pid), args[2], args[3]); e != nil {
			os.Exit(15)
		}
		if SendHandshake(os.Stdout, HandshakeReady, args[4]) != nil {
			os.Exit(16)
		}
		if ReceiveHandshake(os.Stdin, HandshakeCommit, args[4]) != nil {
			os.Exit(17)
		}
		if e := ConfirmLiveParent(h, uint32(pid), args[2], args[3]); e != nil {
			os.Exit(18)
		}
		os.Exit(0)
	}
	h, e := InheritableCurrentProcess()
	if e != nil {
		t.Fatal(e)
	}
	defer windows.CloseHandle(h)
	stamp, e := CreationStamp(h)
	if e != nil {
		t.Fatal(e)
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	token, e := HandshakeToken()
	if e != nil {
		t.Fatal(e)
	}
	r, w, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	defer w.Close()
	cr, cw, e := os.Pipe()
	if e != nil {
		t.Fatal(e)
	}
	defer cr.Close()
	defer cw.Close()
	cmd := exec.Command(exe, "-test.run=^TestInheritedLiveParentProtocol$", "--", strconv.FormatUint(uint64(h), 10), strconv.Itoa(os.Getpid()), stamp, exe, token)
	cmd.Env = append(os.Environ(), "FLARYO_HANDSHAKE_TEST_CHILD=1")
	cmd.Stdout = w
	cmd.Stdin = cr
	cmd.SysProcAttr = &syscall.SysProcAttr{AdditionalInheritedHandles: []syscall.Handle{syscall.Handle(h)}}
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	w.Close()
	cr.Close()
	ready := make(chan error, 1)
	go func() { ready <- ReceiveHandshake(r, HandshakeReady, token) }()
	select {
	case e = <-ready:
		if e != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatal(e)
		}
	case <-time.After(10 * time.Second):
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal("no native READY")
	}
	if e = SendHandshake(cw, HandshakeCommit, token); e != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatal(e)
	}
	cw.Close()
	if e = cmd.Wait(); e != nil {
		t.Fatal(e)
	}
}
