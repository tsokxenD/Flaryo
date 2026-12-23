package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewVsOldAppearanceAndRegion(t *testing.T) {
	path := t.TempDir()
	c, e := loadSettings(path)
	if e != nil || c.WelcomeDone || c.Theme != "system" {
		t.Fatal(c, e)
	}
	if err := os.WriteFile(filepath.Join(path, "settings.json"), []byte(`{"schema":2,"region":"jp","rules":[],"directApps":[],"selectedProfile":"`+strings.Repeat("b", 48)+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, e = loadSettings(path)
	if e != nil || !c.WelcomeDone || c.Region != "auto" || c.ProfileID == "" {
		t.Fatal(c, e)
	}
	app := &application{data: path, cfg: c, router: newRelay()}
	yes := true
	no := false
	for _, a := range []action{{Op: "appearance", Theme: "light", ReduceMotion: &yes}, {Op: "browserButton", Enabled: &no}, {Op: "welcomeDone"}} {
		if e := app.presentationAction(a); e != nil {
			t.Fatal(e)
		}
	}
	stored, e := loadSettings(path)
	if e != nil || stored.Theme != "light" || !stored.ReduceMotion || !stored.WelcomeDone || !stored.BrowserButtonOff || stored.ProfileID != c.ProfileID {
		t.Fatal(stored, e)
	}
	if app.presentationAction(action{Op: "appearance", Theme: "bad", ReduceMotion: &no}) == nil || app.presentationAction(action{Op: "browserButton"}) == nil {
		t.Fatal("accepted invalid setting")
	}
}
func TestQueuedClickInDuplicateURLTab(t *testing.T) {
	pageA, pageB := ovFingerprint("https://one.example/a"), ovFingerprint("https://one.example/a")
	if pageA != pageB {
		t.Fatal("bad fixture")
	}
	if ovPermitToggle(36, false) {
		t.Fatal("must reject queued click when earlier tab identity mismatches, identical URL notwithstanding")
	}
	if !ovPermitToggle(36, true) || !ovPermitToggle(0, false) {
		t.Fatal("ordinary click/host-only fallback")
	}
}
