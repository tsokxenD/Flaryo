package main

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestNativeSitesLiveAndCrashRecovery101(t *testing.T) {
	orig := systemProxyConfig{Flags: 5, AutoURL: "https://old.invalid/settings.pac"}
	system := orig
	writes := 0
	root := t.TempDir()
	p := &proxyOwnership{dir: root, readOverride: func() (systemProxyConfig, error) { return system, nil }, writeOverride: func(v systemProxyConfig) error { system = v; writes++; return nil }}
	sites := []Rule{{"direct.example", true}, {"exact.example", false}, {"evil;*", true}}
	if e := p.setSites(sites); e != nil || writes != 0 {
		t.Fatal("disconnected edit", e)
	}
	if e := p.activate("127.0.0.1:54321"); e != nil {
		t.Fatal(e)
	}
	if system.Bypass != localBypass+";*.direct.example;direct.example;exact.example" || system.AutoURL != "" {
		t.Fatal(system)
	}
	if e := p.setSites(sites); e != nil || writes != 1 {
		t.Fatal(e, writes)
	}
	if e := p.setSites([]Rule{{"other.example", false}}); e != nil || system.Bypass != localBypass+";other.example" || writes != 2 {
		t.Fatal(e, system)
	}
	p.inspect()
	if !p.owns() {
		t.Fatal("lost ownership after live refresh")
	}
	p2 := &proxyOwnership{dir: root, readOverride: p.readOverride, writeOverride: p.writeOverride}
	if e := p2.deactivate(); e != nil || system != orig {
		t.Fatal(e, system)
	}
}
func TestDirectSiteDoesNotOverrideExternalChanges101(t *testing.T) {
	system := systemProxyConfig{}
	p := &proxyOwnership{dir: t.TempDir(), readOverride: func() (systemProxyConfig, error) { return system, nil }, writeOverride: func(v systemProxyConfig) error { system = v; return nil }}
	if e := p.activate("127.0.0.1:54321"); e != nil {
		t.Fatal(e)
	}
	system.Bypass += ";work.invalid"
	before := system
	if e := p.setSites([]Rule{{"other.invalid", true}}); e == nil || system != before {
		t.Fatal("overwrote or accepted an external edit")
	}
}
func TestGroupedDiscordAndSteam101(t *testing.T) {
	const home = discordTestLocal
	base := home + `\Discord\app-1.0.200\`
	main := base + "Discord.exe"
	paths := []string{main, base + "DiscordSystemHelper.exe", base + "DiscordCrashHandler.exe", base + "Discord Helper.exe", base + `modules\discord_voice-1\discord_voice\discord_media.exe`}
	var catalog []RouteApp
	for i, p := range paths {
		catalog = append(catalog, RouteApp{Path: p, Name: appLabel(p), Running: i == 2})
		if !discordMediaPolicy(p, home, []string{main}, func(string) bool { return true }) {
			t.Fatal("helper escaped family: ", p)
		}
	}
	merged := mergeProductRules(append(paths[1:], main), home)
	if len(merged) != 1 || merged[0] != main {
		t.Fatal(merged)
	}
	page := appPagedWithHome(catalog, merged, home, 0, 40)
	if len(page.Apps) != 1 || page.Apps[0].Name != "Discord" || page.Apps[0].Path != main || !page.Apps[0].Running || len(page.Apps[0].Aliases) != 4 {
		t.Fatal(page)
	}
	for _, p := range []string{base + "unknown.exe", base + `modules\arbitrary\discord_voice\discord_media.exe`, home + `\random\DiscordSystemHelper.exe`} {
		if discordMediaPolicy(p, home, merged, func(string) bool { return true }) {
			t.Fatal(p)
		}
	}
	steam := `D:\Steam\steam.exe`
	helper := `D:\Steam\bin\cef\cef.win7x64\steamwebhelper.exe`
	if got := mergeProductRules([]string{helper, steam, `D:\Steam\steamapps\common\random.exe`}, home); len(got) != 2 || got[0] != steam {
		t.Fatal(got)
	}
}
func TestOverlayBrowserIdentities101(t *testing.T) {
	root := `C:\Program Files`
	roots := []string{root}
	for _, tuple := range [][3]string{
		{"Chrome_WidgetWin_0", `Google\Chrome\Application\chrome.exe`, "chrome"}, {"Chrome_WidgetWin_1", `Yandex\YandexBrowser\Application\browser.exe`, "yandex"}, {"Chrome_WidgetWin_1", `Microsoft\Edge\Application\msedge.exe`, "edge"}, {"Chrome_WidgetWin_1", `Programs\Opera GX\120.0.101.1\opera.exe`, "opera"}, {"MozillaWindowClass", `Mozilla Firefox\firefox.exe`, "firefox"}, {"Chrome_WidgetWin_1", `Vivaldi\Application\vivaldi.exe`, "vivaldi"}, {"Chrome_WidgetWin_1", `BraveSoftware\Brave-Browser\Application\brave.exe`, "brave"}, {"MozillaWindowClass", `Google\Chrome\Application\chrome.exe`, ""}, {"Other", `Mozilla Firefox\firefox.exe`, ""}, {"Chrome_WidgetWin_1", `arbitrary\browser.exe`, ""}, {"Chrome_WidgetWin_1", `Programs\opera\extensions\opera.exe`, ""}} {
		if got := overlayBrowser(tuple[0], root+`\`+tuple[1], roots); got != tuple[2] {
			t.Fatal(tuple, got)
		}
	}
}
func TestReleaseDiscoveryFromExisting100(t *testing.T) {
	fetch := func(context.Context, string) (publicRelease, error) {
		return testedRelease(updateRepository, "v1.0.1"), nil
	}
	c := newReleaseChecker(t.TempDir(), updateRepository, "1.0.0", fetch, nil)
	defer c.close()
	c.start(true)
	c.wg.Wait()
	s := c.view()
	if version != "1.0.1a" || s.State != "available" || s.Latest != "1.0.1" || !strings.HasSuffix(s.Asset, "/v1.0.1/Flaryo-1.0.1-Windows-Setup.zip") {
		t.Fatal(s)
	}
}
func TestExportNativeRulesForBrowserFixture(t *testing.T) {
	dest := os.Getenv("FLARYO_TEST_NATIVE_RULES")
	if dest == "" {
		t.Skip("optional Chromium integration fixture")
	}
	b := nativeSiteBypass([]Rule{{"direct.test", true}, {"exact.test", false}})
	if !slices.Contains(strings.Split(b, ";"), "*.direct.test") {
		t.Fatal(b)
	}
	if e := os.WriteFile(dest, []byte(b), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestDirectChildEnvironmentIsScoped101(t *testing.T) {
	in := []string{"Path=X", "Http_Proxy=http://loop.host", "HTTPS_PROXY=proxy", "NO_PROXY=old", "privateSetting=leave"}
	out := discordDirectEnvironment(in)
	if !slices.Equal(out, []string{"Path=X", "privateSetting=leave", "NO_PROXY=*"}) || len(in) != 5 {
		t.Fatal("invalid child policy", out)
	}
}
