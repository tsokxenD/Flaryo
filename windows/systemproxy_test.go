package main

import (
	"os"
	"testing"
)

func TestProxyOwnershipRestoresPriorAndHonorsExternalEdits(t *testing.T) {
	prev := systemProxyConfig{Flags: 5, AutoURL: "https://company.example/config.pac", Bypass: "intranet"}
	system := prev
	p := &proxyOwnership{dir: t.TempDir(), readOverride: func() (systemProxyConfig, error) { return system, nil }, writeOverride: func(v systemProxyConfig) error { system = v; return nil }}
	if e := p.activate("127.0.0.1:52345"); e != nil {
		t.Fatal(e)
	}
	if !p.owns() || system.AutoURL != "" {
		t.Fatalf("did not acquire cleanly")
	}
	if e := p.deactivate(); e != nil {
		t.Fatal(e)
	}
	if system != prev {
		t.Fatalf("prior was not restored: %+v", system)
	}
	if _, e := os.Stat(p.journalPath()); !os.IsNotExist(e) {
		t.Fatal("journal not cleared")
	}
	if e := p.activate("127.0.0.1:52345"); e != nil {
		t.Fatal(e)
	}
	system = systemProxyConfig{Flags: 2, Server: "new-user-proxy.example:3218"}
	p.inspect()
	if p.owns() {
		t.Fatal("reported owned after external edit")
	}
	if e := p.deactivate(); e != nil {
		t.Fatal(e)
	}
	if system.Server != "new-user-proxy.example:3218" {
		t.Fatal("overwrote external proxy change")
	}
}
func TestProxyOwnershipRecoversAfterUnexpectedExit(t *testing.T) {
	sys := systemProxyConfig{Flags: 1, Server: "kept.example:8181"}
	prior := sys
	dir := t.TempDir()
	newOwner := func() *proxyOwnership {
		return &proxyOwnership{dir: dir, readOverride: func() (systemProxyConfig, error) { return sys, nil }, writeOverride: func(v systemProxyConfig) error { sys = v; return nil }}
	}
	if e := newOwner().activate("127.0.0.1:59612"); e != nil {
		t.Fatal(e)
	}
	if e := newOwner().deactivate(); e != nil {
		t.Fatal(e)
	}
	if sys != prior {
		t.Fatalf("startup recovery did not restore baseline: %+v", sys)
	}
}
