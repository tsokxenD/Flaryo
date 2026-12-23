package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"testing"
)

func TestProfileModulePinAndSafeEntries(t *testing.T) {
	b := &bytes.Buffer{}
	z := zip.NewWriter(b)
	for n, v := range map[string]string{"xray.exe": "MZtest", "LICENSE": "fixture", "../../elsewhere.txt": "ignored"} {
		w, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		_, _ = w.Write([]byte(v))
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(b.Bytes())
	pin := hex.EncodeToString(sum[:])
	exe, lic, e := modulePayload(b.Bytes(), pin)
	if e != nil || string(exe) != "MZtest" || string(lic) != "fixture" {
		t.Fatal("fixture not extracted safely")
	}
	if _, _, e = modulePayload(b.Bytes(), "invalid"); e == nil {
		t.Fatal("checksum guard failed")
	}
	for _, raw := range []string{"http://github.com/foo", "https://github.com/other/release", "https://elsewhere.example/anything", "https://release-assets.githubusercontent.com:8443/anything"} {
		u, _ := url.Parse(raw)
		if allowedModuleURL(u) {
			t.Fatalf("unsafe redirect accepted")
		}
	}
	u, _ := url.Parse(officialModuleURL)
	if !allowedModuleURL(u) {
		t.Fatal("official pinned endpoint rejected")
	}
}
