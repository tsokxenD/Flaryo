//go:build windows

package main

// The original native dashboard now lives in an isolated child of this same
// executable. Neither the child nor this interface owns Tor or WinINet.
import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"
)

const dashboardArg = "--private-dashboard-worker"

type dashCommand struct {
	Op, Address, Data, Theme string
	Compact, Reduce          bool
}
type dashProcess struct {
	cmd     *exec.Cmd
	input   io.WriteCloser
	queue   chan dashCommand
	done    chan struct{}
	spawned time.Time
}
type dashboardWindow struct {
	mu                        sync.Mutex
	running                   *dashProcess
	address, data, theme      string
	compact, reduce, finished bool
	showRequested             time.Time
}

func (d *dashboardWindow) launchLocked() {
	if d.finished {
		return
	}
	exe, e := os.Executable()
	if e != nil {
		return
	}
	cmd := exec.Command(exe, dashboardArg)
	// The private random dashboard URL is sent over the inherited anonymous pipe,
	// not exposed in command-line arguments or saved to disk.
	pipe, e := cmd.StdinPipe()
	if e != nil {
		return
	}
	if e = cmd.Start(); e != nil {
		pipe.Close()
		return
	}
	p := &dashProcess{cmd: cmd, input: pipe, queue: make(chan dashCommand, 32), done: make(chan struct{}), spawned: time.Now()}
	d.running = p
	p.queue <- dashCommand{Op: "init", Address: d.address, Data: d.data, Theme: d.theme, Compact: d.compact, Reduce: d.reduce}
	go func() {
		enc := json.NewEncoder(p.input)
		defer p.input.Close()
		for {
			select {
			case <-p.done:
				return
			case q := <-p.queue:
				if enc.Encode(q) != nil {
					return
				}
			}
		}
	}()
	go func() {
		_ = p.cmd.Wait()
		close(p.done)
		d.mu.Lock()
		if d.running == p {
			d.running = nil
			// Only a new explicit tray click immediately before this previous worker
			// closed can request a replacement. Never respawn an ordinary closed UI.
			if !d.finished && d.showRequested.After(p.spawned) && time.Since(d.showRequested) < 700*time.Millisecond {
				d.launchLocked()
			}
		}
		d.mu.Unlock()
		debug.FreeOSMemory()
	}()
}
func (d *dashboardWindow) sendLocked(q dashCommand) {
	if p := d.running; p != nil {
		select {
		case p.queue <- q:
		case <-p.done:
		default: // only UI presentation commands; never block core or tray
			go func() {
				select {
				case p.queue <- q:
				case <-p.done:
				case <-time.After(time.Second):
				}
			}()
		}
	}
}
func (d *dashboardWindow) open(address, data string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.finished {
		return
	}
	d.address = address
	d.data = data
	d.showRequested = time.Now()
	if d.running == nil {
		d.launchLocked()
	} else {
		d.sendLocked(dashCommand{Op: "show"})
	}
}
func (d *dashboardWindow) close() {
	d.mu.Lock()
	d.finished = true
	p := d.running
	if p != nil {
		_ = p.input.Close()
	}
	d.mu.Unlock()
	if p != nil {
		select {
		case <-p.done:
		case <-time.After(2 * time.Second):
			_ = p.cmd.Process.Kill()
		}
	}
}
func (d *dashboardWindow) setTheme(theme string) {
	setDashboardPalette(theme)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.theme = theme
	d.sendLocked(dashCommand{Op: "theme", Theme: theme})
}
func (d *dashboardWindow) setSetupMode(c, r bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.compact = c
	d.reduce = r
	d.sendLocked(dashCommand{Op: "shape", Compact: c, Reduce: r})
}
func dashboardWorker() error {
	dec := json.NewDecoder(os.Stdin)
	var q dashCommand
	if e := dec.Decode(&q); e != nil {
		return e
	}
	u, e := url.Parse(q.Address)
	if e != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.User != nil || !filepath.IsAbs(q.Data) || q.Op != "init" {
		return io.ErrUnexpectedEOF
	}
	_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "--disable-background-networking --renderer-process-limit=1 --disable-features=OptimizationHints,msEdgeShoppingAssistant")
	d := &nativeDashboard{worker: true}
	d.setTheme(q.Theme)
	d.setSetupMode(q.Compact, q.Reduce)
	address, data := q.Address, q.Data
	d.open(address, data)
	for {
		var q dashCommand
		if dec.Decode(&q) != nil {
			d.close()
			return nil
		}
		switch q.Op {
		case "show":
			d.open(address, data)
		case "theme", "preview":
			d.setTheme(q.Theme)
		case "shape":
			d.setSetupMode(q.Compact, q.Reduce)
		}
	}
}
func runDashboardWorker() bool {
	if len(os.Args) != 2 || os.Args[1] != dashboardArg {
		return false
	}
	if e := dashboardWorker(); e != nil {
		alert(e.Error())
	}
	return true
}

func (d *dashboardWindow) previewTheme(theme string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.sendLocked(dashCommand{Op: "preview", Theme: theme})
}
