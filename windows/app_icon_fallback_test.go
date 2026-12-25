package main

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"testing"
)

func TestFallbackAppIconsValidAndDistinct(t *testing.T) {
	a, b := fallbackAppIcon("Discord"), fallbackAppIcon("Steam")
	if a == b || a != fallbackAppIcon("Discord") {
		t.Fatal("not recognizable/stable")
	}
	for _, v := range []string{a, b, fallbackAppIcon("Неизвестное приложение")} {
		if !strings.HasPrefix(v, "data:image/png;base64,") {
			t.Fatal("bad MIME")
		}
		p, e := base64.StdEncoding.DecodeString(v[22:])
		if e != nil {
			t.Fatal(e)
		}
		img, e := png.Decode(bytes.NewReader(p))
		if e != nil || img.Bounds().Dx() != 32 || img.Bounds().Dy() != 32 {
			t.Fatal("bad fallback PNG")
		}
	}
}
