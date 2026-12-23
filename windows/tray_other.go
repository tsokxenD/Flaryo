//go:build !windows

package main

func startTray(actions trayActions) error { return nil }
func stopTray()                           {}

func revealProfileImport() bool { return false }

func noteTrayConnectionState(uint32) {}
