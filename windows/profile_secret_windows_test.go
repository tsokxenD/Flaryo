//go:build windows

package main

import (
	"bytes"
	"testing"
)

func TestProfileWindowsProtectsPrivateFields(t *testing.T) {
	sample := []byte("synthetic-only-test-credential")
	a, e := profileCrypt(sample, true)
	if e != nil || bytes.Contains(a, sample) {
		t.Fatal("DPAPI did not encrypt test profile")
	}
	b, e := profileCrypt(a, false)
	if e != nil || !bytes.Equal(b, sample) {
		t.Fatal("DPAPI could not restore test profile")
	}
	a[len(a)/2] ^= 0xff
	if _, e = profileCrypt(a, false); e == nil {
		t.Fatal("damaged DPAPI record was accepted")
	}
}
