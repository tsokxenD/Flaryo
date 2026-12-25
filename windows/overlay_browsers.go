package main

import "strings"

// Require a matching primary top-level HWND class, executable name AND product
// directory. browser.exe, Electron or an arbitrary render widget is not a
// browser identity. Non-standard/portable paths that cannot be identified are
// left alone. The subsequent native address-bar checks are still required.
func overlayBrowser(cls, path string, roots []string) string {
	if !validRouteAppPath(path) {
		return ""
	}
	p := strings.ToLower(path)
	for _, root := range roots {
		if !validRouteAppPath(root + `\probe.exe`) {
			continue
		}
		pre := strings.ToLower(root) + `\`
		rel, ok := strings.CutPrefix(p, pre)
		if !ok {
			continue
		}
		if cls == "MozillaWindowClass" && rel == `mozilla firefox\firefox.exe` {
			return "firefox"
		}
		if !ovChromeClass(cls) {
			continue
		}
		switch rel {
		case `google\chrome\application\chrome.exe`, `google\chrome beta\application\chrome.exe`, `google\chrome sxs\application\chrome.exe`:
			return "chrome"
		case `microsoft\edge\application\msedge.exe`, `microsoft\edge beta\application\msedge.exe`, `microsoft\edge dev\application\msedge.exe`:
			return "edge"
		case `bravesoftware\brave-browser\application\brave.exe`, `bravesoftware\brave-browser-beta\application\brave.exe`:
			return "brave"
		case `yandex\yandexbrowser\application\browser.exe`:
			return "yandex"
		case `vivaldi\application\vivaldi.exe`:
			return "vivaldi"
		}
		x := strings.Split(strings.TrimPrefix(rel, `programs\`), `\`)
		if (len(x) == 2 || len(x) == 3 && ovBrowserVersion(x[1])) && (x[0] == "opera" || x[0] == "opera gx" || x[0] == "opera stable") && x[len(x)-1] == "opera.exe" {
			return "opera"
		}
	}
	return ""
}
func ovBrowserVersion(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 4 {
		return false
	}
	for _, v := range parts {
		if v == "" || len(v) > 9 {
			return false
		}
		for _, c := range v {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}
