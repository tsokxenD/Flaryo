//go:build !windows || !amd64

package main

// Non-Windows test/dev hosts accept browsers' already-canonical A-labels.
func siteInputASCII(h string) string { return h }
