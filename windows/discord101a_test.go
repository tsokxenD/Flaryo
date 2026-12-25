package main

import (
	"strings"
	"testing"
)

func TestDiscordAutomatedSitesAreScoped(t *testing.T) {
	home := discordTestLocal
	main := home + `\Discord\phoenix-2.0.102170\Discord.exe`
	c := configDefaults()
	c.Rules = []Rule{{Host: "explicit.test"}, {Host: "discord.gg"}}
	c.DirectApps = []string{main}
	r := c.directSitesFor(home)
	for _, h := range []string{"discord.com", "gateway.discord.gg", "eu-central.discord.media", "cdn.discordapp.com", "gw.discordapp.net", "explicit.test", "google.ru"} {
		if !matchRule(r, h) {
			t.Fatal("missing", h)
		}
	}
	for _, h := range []string{"chatgpt.com", "api.openai.com", "notdiscord.com", "discord.media.evil.test", "other.test"} {
		if matchRule(r, h) {
			t.Fatal("leak", h)
		}
	}
	if strings.Contains(nativeSiteBypass(r), "chatgpt.com") {
		t.Fatal("global chatgpt change")
	}
	c.DirectApps = nil
	r = c.directSitesFor(home)
	if !matchRule(r, "discord.gg") || matchRule(r, "gateway.discord.gg") || matchRule(r, "discord.media") || !matchRule(r, "explicit.test") {
		t.Fatal("auto removal overrode manual sites")
	}
	c.DirectApps = []string{`C:\Fake\Discord.exe`}
	if matchRule(c.directSitesFor(home), "discord.media") {
		t.Fatal("unrelated exe activates group")
	}
}
func TestActualDiscordHelperNames101a(t *testing.T) {
	home := discordTestLocal
	root := home + `\Discord\phoenix-2.0.102170\`
	for _, n := range []string{"Discord Helper (Crash Handler).exe", "video-codec-probe.exe", `modules\discord_clips-0\discord_clips\discord_clips.exe`} {
		if discordRouteFamily(root+n, home) != "discord" || !discordMediaPolicy(root+n, home, []string{root + "Discord.exe"}, func(string) bool { return true }) {
			t.Fatal(n)
		}
	}
}
func TestVersionSuffixOrdering101a(t *testing.T) {
	for _, pair := range [][2]string{{"v1.0.1a", "1.0.1"}, {"v1.0.1b", "1.0.1a"}, {"v1.0.2", "1.0.1a"}} {
		if !newerRelease(pair[0], pair[1]) || newerRelease(pair[1], pair[0]) {
			t.Fatal(pair)
		}
	}
	for _, x := range []string{"v1.0.1rc1", "v1.0.1-rc.1", "v1.0.1a/../", "v1.0.01a", "v1.0.1A"} {
		if newerRelease(x, "1.0.1") {
			t.Fatal(x)
		}
	}
}
