package main

import (
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

// A soft Go heap budget, not a dishonest process-tree RAM cap. No network
// buffers or protocol functionality are discarded.
func configureMemory() {
	if runtime.GOMAXPROCS(0) > 4 {
		runtime.GOMAXPROCS(4)
	}
	debug.SetGCPercent(65)
	debug.SetMemoryLimit(32 << 20)
}
func releaseIdleMemory() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	if m.HeapIdle > m.HeapReleased+8<<20 {
		debug.FreeOSMemory()
	}
}
func startIdleMemory() func() {
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(75 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				releaseIdleMemory()
			}
		}
	}()
	return func() { close(stop) }
}

// These are soft budgets of Go-based external transports (lyrebird/Xray).
// The upstream Tor C process ignores them. No protocol flags or queue caps.
func transportMemory(cmd *exec.Cmd) {
	env := os.Environ()
	out := env[:0]
	for _, entry := range env {
		k, _, _ := strings.Cut(entry, "=")
		if k == "GOMEMLIMIT" || k == "GOGC" || k == "GOMAXPROCS" {
			continue
		}
		out = append(out, entry)
	}
	cmd.Env = append(out, "GOMEMLIMIT=64MiB", "GOGC=80", "GOMAXPROCS=4")
}
