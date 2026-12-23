//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
)

func prepareChild(*exec.Cmd) {}
func watchChild(cmd *exec.Cmd) func() {
	return func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	}
}
func alert(s string) { fmt.Fprintln(os.Stderr, s) }

func instanceLock(string, bool) (func(), error) { return func() {}, nil }
