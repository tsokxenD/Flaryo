//go:build windows

package main

import "testing"

func TestCatalogDisplayIconPath(t *testing.T) {
	for _, tt := range []struct{ text, want string }{
		{`"C:\Program Files\Acme\Game.exe",0`, `C:\Program Files\Acme\Game.exe`},
		{` C:\Games\one,two\Game.exe, -17 `, `C:\Games\one,two\Game.exe`},
		{`"C:\Игры\Машина.EXE"`, `C:\Игры\Машина.EXE`},
		{`C:\Games\One\Game.exe`, `C:\Games\One\Game.exe`},
		{`"C:\Program Files\Acme\Game.exe",not-an-index`, ""},
		{`"C:\Program Files\Acme\Game.exe",2147483648`, ""},
		{`"C:\Program Files\Acme\Game.exe" --flag`, ""},
		{`"C:\Games\Game.exe`, ""},
		{`C:\Games\Game.dll,3`, ""},
		{`C:\Games\Game.exe,1,2`, ""},
		{`\\server\share\Game.exe,0`, ""},
		{`C:\Games\Game.exe:script`, ""},
		{`..\Game.exe`, ""},
		{`C:\Games\unins000.exe,0`, ""},
		{`@C:\Games\Game.exe,-1`, ""},
		{"C:\\Games\\Game.exe\n", ""},
	} {
		if got := acDisplayExe(tt.text); got != tt.want {
			t.Errorf("%q: got %q; want %q", tt.text, got, tt.want)
		}
	}
}

func TestCatalogInstalledMergeAndFilters(t *testing.T) {
	path := `C:\Apps\paint.exe`
	out := map[string]RouteApp{`c:\apps\paint.exe`: {Path: path, Name: "paint", Icon: "known", Running: true}}
	acMergeInstalled(out, path, "Paint Studio")
	acMergeInstalled(out, path, "Later data")
	if v := out[`c:\apps\paint.exe`]; v.Name != "Paint Studio" || !v.Running || v.Path != path || v.Icon != "known" {
		t.Fatalf("friendly metadata must not replace route identity or active/window icon info: %+v", v)
	}
	if acDisplayName("Игровая студия") != "Игровая студия" || acDisplayName("test\u202Espoof") != "" {
		t.Fatal("display-name safety or Unicode normalization failed")
	}
	for _, tc := range []struct {
		name string
		keep bool
	}{
		{`C:\Windows\System32\svchost.exe`, false},
		{`C:\Windows\notepad.exe`, true},
		{`C:\WindowsGames\awesome.exe`, true},
		{`D:\Apps\special.exe`, true},
	} {
		if got := acDesktopPath(`C:\Windows`, tc.name); got != tc.keep {
			t.Errorf("desktop filter: %q got %v want %v", tc.name, got, tc.keep)
		}
	}
}
