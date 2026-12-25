//go:build !windows

package main

import (
	"fmt"
	"os"
)

type dashboardWindow struct{}

func (*dashboardWindow) open(address, data string) { fmt.Println(address) }
func (*dashboardWindow) close()                    {}
func atomicSettingsReplace(a, b string) error      { return os.Rename(a, b) }

func (*dashboardWindow) setTheme(string) {}

func (*dashboardWindow) setSetupMode(bool, bool) {}

func (*dashboardWindow) previewTheme(string) {}
