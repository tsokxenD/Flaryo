package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSetupRoutesAtomicAdditive(t *testing.T) {
	c := configDefaults()
	c.Theme = "dark"
	c.Region = "ca"
	c.Rules = []Rule{{Host: "old.example"}, {Host: "wild.example", Subdomains: true}}
	c.DirectApps = []string{`C:\Old\old.exe`}
	c.SiteIconAutoOff = true
	a := &application{cfg: c, data: t.TempDir(), router: &relay{}}
	p := `D:\Steam\cs2.exe`
	present := func(x []string) bool { return len(x) == 1 && x[0] == p }
	for _, bad := range []struct{ hosts, paths []string }{{[]string{"extra.example", "*."}, nil}, {[]string{"extra.example"}, []string{`C:\Never\ghost.exe`}}, {[]string{"extra.example"}, []string{"malformed"}}} {
		if e := a.applySetupRoutes(bad.hosts, bad.paths, present); e == nil {
			t.Fatal("expected refusal")
		}
		if !reflect.DeepEqual(a.config(), c) {
			t.Fatal("partial save")
		}
	}
	argv := []string{"*.added.example", "wild.example", "added.example"}
	for i := 0; i < 2; i++ {
		if e := a.applySetupRoutes(argv, []string{p}, present); e != nil {
			t.Fatal(e)
		}
	}
	result := a.config()
	loaded, e := loadSettings(a.data)
	if e != nil || !reflect.DeepEqual(loaded, result) || len(result.DirectApps) != 2 || result.DirectApps[0] != c.DirectApps[0] || len(result.Rules) != 3 || !matchRule(result.Rules, "www.added.example") || !matchRule(result.Rules, "a.wild.example") || matchRule(result.Rules, "a.old.example") || result.WelcomeDone || result.Region != "ca" || result.Theme != "dark" || a.desired.Load() {
		t.Fatalf("config/state mismatch: %v", e)
	}
	b := &application{cfg: configDefaults(), data: filepath.Join(t.TempDir(), "missing"), router: &relay{}}
	if e := b.applySetupRoutes([]string{"new.example"}, nil, nil); e == nil || len(b.config().Rules) != 0 {
		t.Fatal("failed disk write changed routing")
	}
	if e := b.applySetupRoutes(nil, nil, nil); e != nil {
		t.Fatal("empty selection was not a no-op")
	}
	if _, e := os.Stat(filepath.Join(b.data, "settings.json")); !os.IsNotExist(e) {
		t.Fatal("empty selection wrote settings")
	}
}
