//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"strconv"
)

func launchBinaryUpdater(runner, root, tag string, a verifiedAsset, old string, resumeMode string) error {
	h := windows.CurrentProcess()
	var born, end, k, u windows.Filetime
	if e := windows.GetProcessTimes(h, &born, &end, &k, &u); e != nil {
		return e
	}
	want := resumeMode
	cmd := exec.Command(runner, root, strconv.Itoa(os.Getpid()), tag, a.Digest, strconv.FormatInt(a.Size, 10), old, want, strconv.FormatUint(uint64(born.HighDateTime)<<32|uint64(born.LowDateTime), 10))
	if e := cmd.Start(); e != nil {
		return e
	}
	_ = cmd.Process.Release()
	return nil
}
