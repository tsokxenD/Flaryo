package main

import (
	"slices"
	"testing"
)

const discordTestLocal = `C:\Users\Tester\AppData\Local`

func TestDiscordRouteAppSquirrelUpdates(t *testing.T) {
	prior := discordTestLocal + `\Discord\app-1.0.812\Discord.exe`
	current := discordTestLocal + `\Discord\app-1.0.1050\Discord.exe`
	if got, want := discordRouteFamily(prior, discordTestLocal), discordRouteFamily(current, discordTestLocal); got == "" || got != want {
		t.Fatalf("updated Discord should retain its identity: %q vs %q", got, want)
	}
	for _, unrelated := range []string{
		`C:\Users\Someone\AppData\Local\Discord\app-1.0.1050\Discord.exe`,
		`C:\fake\Discord\app-1.0.1050\Discord.exe`,
		discordTestLocal + `backup\Discord\app-1.0.1050\Discord.exe`,
		discordTestLocal + `\Discord\app-next\Discord.exe`,
		discordTestLocal + `\Discord\app-...\Discord.exe`,
		discordTestLocal + `\Discord\app-1.0.1050\resources\Discord.exe`,
		discordTestLocal + `\Discord\app-1.0.1050\Update.exe`,
		discordTestLocal + `\Discord\Update.exe`,
		discordTestLocal + `\DiscordCanary\app-1.0.1050\Discord.exe`,
		discordTestLocal + `\DiscordPTB\app-1.0.1050\DiscordPTB.exe`,
	} {
		if discordRouteFamily(unrelated, discordTestLocal) == discordRouteFamily(prior, discordTestLocal) {
			t.Fatalf("matched unrelated executable %q", unrelated)
		}
	}
}

func TestDiscordRouteAppPageMergesStaleAndLivePath(t *testing.T) {
	saved := discordTestLocal + `\Discord\app-1.0.812\Discord.exe`
	resources := discordTestLocal + `\Discord\app-1.0.0999\Discord.exe`
	current := discordTestLocal + `\Discord\app-1.0.1050\Discord.exe`
	apps := []RouteApp{{Path: resources, Name: "Discord"}, {Path: current, Name: "Discord", Running: true}}
	p := appPagedWithHome(apps, []string{saved}, discordTestLocal, 0, 40)
	if len(p.Apps) != 1 || p.Apps[0].Path != current || !p.Apps[0].Running || !slices.Contains(p.Apps[0].Aliases, saved) {
		t.Fatalf("expected live executable with existing alias: %#v", p)
	}
}

func TestDiscordPhoenixRoutesMatchLegacyAndSelectedMedia(t *testing.T) {
	legacy := discordTestLocal + `\Discord\app-1.0.920\Discord.exe`
	now := discordTestLocal + `\Discord\phoenix-2.0.101989\Discord.exe`
	media := discordTestLocal + `\Discord\phoenix-2.0.101989\discord_media.exe`
	crash := discordTestLocal + `\Discord\phoenix-2.0.101989\DiscordSystemHelper.exe`
	family := discordRouteFamily(legacy, discordTestLocal)
	for _, match := range []string{legacy, now, media} {
		if family != "discord" || discordRouteFamily(match, discordTestLocal) != family {
			t.Errorf("Discord alias failed: %q", match)
		}
	}
	for _, blocked := range []string{
		crash, discordTestLocal + `\Discord\phoenix-2.0.101989\Update.exe`,
		discordTestLocal + `\Discord\phoenix-2.0.101989\resources\discord_media.exe`,
		discordTestLocal + `\Discord\app-2.0.101989\discord_media.exe`,
		discordTestLocal + `\Discord\phoenix-2.0.101989-beta\Discord.exe`,
		discordTestLocal + `\Discord\phoenix-2.0.1019890000\Discord.exe`,
		discordTestLocal + `\Discord\phoenix-2..101989\Discord.exe`,
		discordTestLocal + `\DiscordBackup\phoenix-2.0.101989\Discord.exe`,
		discordTestLocal + `\DiscordPTB\phoenix-2.0.101989\discord_media.exe`,
		`C:\Users\Other\AppData\Local\Discord\phoenix-2.0.101989\Discord.exe`,
	} {
		if discordRouteFamily(blocked, discordTestLocal) == family {
			t.Errorf("unexpected Discord alias: %q", blocked)
		}
	}
	page := appPagedWithHome([]RouteApp{
		{Path: media, Name: "Discord Media"},
		{Path: legacy, Name: "Discord"},
		{Path: now, Name: "Discord"},
	}, []string{legacy, media}, discordTestLocal, 0, 20)
	if len(page.Apps) != 1 || page.Apps[0].Path != now || !slices.Contains(page.Apps[0].Aliases, legacy) || !slices.Contains(page.Apps[0].Aliases, media) {
		t.Fatalf("expected one latest real main entry and two saved aliases: %+v", page)
	}
}
