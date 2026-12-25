package main

import "strings"

// Helpers must be in the actual current user's Discord install. Optional nested
// paths are limited to an exact known module name (and numeric revision).
func discordRelativeExe(p []string) bool {
	if len(p) == 1 {
		return true
	}
	if len(p) != 4 || p[0] != "modules" || !discordHelperName(p[3]) {
		return false
	}
	for _, mod := range []string{"discord_voice", "discord_utils", "discord_hook", "discord_desktop_core", "discord_clips"} {
		if p[2] != mod {
			continue
		}
		stem, n, ok := strings.Cut(p[1], "-")
		if stem != mod {
			return false
		}
		if !ok {
			return true
		}
		if len(n) == 0 || len(n) > 9 {
			return false
		}
		for _, c := range n {
			if c < '0' || c > '9' {
				return false
			}
		}
		return true
	}
	return false
}
func discordHelperName(exe string) bool {
	switch exe {
	case "discord_media.exe", "discord_voice.exe", "discordsystemhelper.exe", "discordcrashhandler.exe", "discordcrashreporter.exe", "discordhelper.exe", "discord helper.exe", "discord_crash_handler.exe", "discordcrash.exe", "crashpad_handler.exe", "discordhookhelper.exe", "discordhookhelper64.exe", "discord system helper.exe", "discord crash handler.exe", "discord helper (crash handler).exe", "video-codec-probe.exe", "discord_clips.exe":
		return true
	}
	return false
}
func steamRoot(path string) string {
	if !validRouteAppPath(path) {
		return ""
	}
	s := strings.ToLower(path)
	// Do not claim games, the overlay or system WebView processes. These are
	// precise native Steam/CEF layouts only; verify steam.exe on disk at use.
	for _, suffix := range []string{`\steam.exe`, `\bin\cef\cef.win7x64\steamwebhelper.exe`, `\bin\cef\cef.win7\steamwebhelper.exe`, `\bin\cef\cef.win64\steamwebhelper.exe`, `\bin\steamwebhelper.exe`} {
		if root, ok := strings.CutSuffix(s, suffix); ok && strings.HasSuffix(root, `\steam`) {
			return root
		}
	}
	return ""
}
func productLabel(k string) string {
	switch k {
	case "discord:discord":
		return "Discord"
	case "discord:discordptb":
		return "Discord PTB"
	case "discord:discordcanary":
		return "Discord Canary"
	case "discord:discorddevelopment":
		return "Discord Development"
	}
	if strings.HasPrefix(k, "steam:") {
		return "Steam"
	}
	return ""
}
func isProductHelper(path string) bool {
	n := strings.ToLower(appLabel(path)) + ".exe"
	return discordHelperName(n) || n == "steamwebhelper.exe"
}
func distinctPaths(main string, in []string) []string {
	seen := map[string]bool{strings.ToLower(main): true}
	var out []string
	for _, p := range in {
		k := strings.ToLower(p)
		if !seen[k] {
			out = append(out, p)
			seen[k] = true
		}
	}
	return out
}
func mergeProductRules(in []string, home string) []string {
	out := make([]string, 0, len(in))
	at := map[string]int{}
	for _, p := range in {
		k := routeAppKey(p, home)
		if i, ok := at[k]; ok {
			if isProductHelper(out[i]) && !isProductHelper(p) {
				out[i] = p
			}
			continue
		}
		at[k] = len(out)
		out = append(out, p)
	}
	return out
}

// Only the explicitly launched application and its children get this private
// environment. Machine/user environment and Flaryo's own proxy are untouched.
func discordDirectEnvironment(in []string) []string {
	out := make([]string, 0, len(in)+1)
	for _, s := range in {
		k, _, _ := strings.Cut(s, "=")
		switch strings.ToUpper(k) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "FTP_PROXY", "WS_PROXY", "WSS_PROXY", "NO_PROXY":
			continue
		}
		out = append(out, s)
	}
	return append(out, "NO_PROXY=*")
}
