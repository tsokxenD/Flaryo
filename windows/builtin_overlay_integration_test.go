package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewBuiltinConnectionLeavesProfileSaved(t *testing.T) {
	root := t.TempDir()
	cfg := configDefaults()
	cfg.ProfileID = strings.Repeat("a", 48)
	if err := saveSettings(root, cfg); err != nil {
		t.Fatal(err)
	}
	transport := newTor(root, "", newRelay(), root)
	app := &application{data: root, cfg: cfg, tor: transport, ownership: &proxyOwnership{dir: root}, profiles: newProfileBook(root), wakeProxy: make(chan struct{}, 1)}
	app.connectBuiltin()
	if s := transport.snapshot(); s.State != "failed" || s.Region != "auto" {
		t.Fatalf("expected built-in error for absent engine, got %+v", s)
	}
	if app.config().ProfileID != cfg.ProfileID {
		t.Fatal("stored selection overwritten")
	}
	saved, err := loadSettings(root)
	if err != nil || saved.ProfileID != cfg.ProfileID {
		t.Fatal("persisted selection changed", err)
	}
}
func TestBrowserTogglePlusAndMinusPersistBeforeRefresh(t *testing.T) {
	root := t.TempDir()
	app := &application{data: root, cfg: configDefaults(), router: newRelay()}
	n := 0
	for _, want := range []bool{true, false} {
		changed, reloaded := ovAfterCommit(func() error {
			direct, err := app.toggleSite("one.example")
			if err != nil {
				return err
			}
			if direct != want {
				return errors.New("route mismatch")
			}
			return nil
		}, func() bool { return true }, func() bool {
			loaded, err := loadSettings(root)
			if err != nil || matchRule(loaded.Rules, "one.example") != want || app.isDirect("one.example") != want || app.isDirect("other.example") {
				t.Fatal("reload called before committed state", err)
			}
			n++
			return true
		})
		if !changed || !reloaded {
			t.Fatal("missing route apply/reload")
		}
	}
	if n != 2 {
		t.Fatal("wrong reload count", n)
	}
	if _, err := os.Stat(filepath.Join(root, "settings.json")); err != nil {
		t.Fatal(err)
	}
}
