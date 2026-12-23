package main

import (
	"strings"
	"testing"
)

// Use process relationships rather than exempting a helper name globally.
// This models a user selecting the stable launcher or the preceding version;
// the HTTPS socket belongs to a helper of the currently running version.
func TestFaceitAppUpdatedRendererScope(t *testing.T) {
	home := `C:\Users\Viewer\AppData\Local`
	root := home + `\FACEIT`
	app := root + `\app-2.11.5\FACEIT.exe`
	parent := root + `\app-2.11.5\bin\QtWebEngineProcess.exe`
	web := root + `\app-2.11.5\bin\libexec\QtWebEngineProcess.exe`
	live := map[uint32]ownerProcess{33: {web, 22, 30}, 22: {parent, 11, 20}, 11: {app, 1, 10}}
	lookup := func(pid uint32) (ownerProcess, bool) { v, ok := live[pid]; return v, ok }
	direct := func(selected string) bool {
		return scopedRenderer(33, web, rendererAnchors(web, []string{selected}, home), lookup, strings.EqualFold)
	}
	for _, saved := range []string{root + `\FACEIT.exe`, root + `\app-2.10.4\FACEIT.exe`, app} {
		if !direct(saved) {
			t.Fatalf("verified helper not matched for %s", saved)
		}
	}
	for _, saved := range []string{home + `\Programs\FACEIT\FACEIT.exe`, home + `\Other\FACEIT.exe`, root + `\app-2.10.4\FACEITService.exe`, `C:\Users\Other\AppData\Local\FACEIT\FACEIT.exe`} {
		if direct(saved) {
			t.Fatal("cross-install match", saved)
		}
	}
	saved := root + `\app-2.10.4\FACEIT.exe`
	live[11] = ownerProcess{root + `\app-2.10.7\FACEIT.exe`, 1, 10}
	if direct(saved) {
		t.Fatal("parent from unrelated version")
	}
	live[11] = ownerProcess{app, 1, 45}
	if direct(saved) {
		t.Fatal("reused parent PID")
	}
	live[11] = ownerProcess{app, 1, 10}
	live[22] = ownerProcess{`C:\Shared\msedgewebview2.exe`, 11, 20}
	if direct(saved) {
		t.Fatal("shared intermediates not scoped")
	}
	live[22] = ownerProcess{parent, 11, 20}
	for _, p := range []string{root + `\app-2.11.5\Update.exe`, root + `\app-2.11.5\faceitservice.exe`, `C:\Program Files (x86)\Microsoft\EdgeWebView\Application\120\msedgewebview2.exe`, root + `\app-2.11.5\game.exe`, home + `\FACEIT AC\QtWebEngineProcess.exe`, home + `\Other\app-2.11.5\QtWebEngineProcess.exe`} {
		if a := rendererAnchors(p, []string{saved}, home); len(a) != 0 {
			t.Fatal("not an eligible FACEIT renderer", p, a)
		}
	}
}

func TestFaceitAppExistingTunnelsUseUpdatedWorker(t *testing.T) {
	home := `C:\Users\Me\AppData\Local`
	previous := home + `\FACEIT\app-2.10.4\FACEIT.exe`
	current := home + `\FACEIT\app-2.11.5\FACEIT.exe`
	owner := home + `\FACEIT\app-2.11.5\bin\QtWebEngineProcess.exe`
	procs := map[uint32]ownerProcess{200: {owner, 100, 2}, 100: {current, 1, 1}}
	checkCurrentAppTunnels(t, previous, func(bypass []string) bool {
		lookup := func(pid uint32) (ownerProcess, bool) { p, ok := procs[pid]; return p, ok }
		return scopedRenderer(200, owner, rendererAnchors(owner, bypass, home), lookup, strings.EqualFold)
	})
}
