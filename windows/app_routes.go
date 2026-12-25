package main

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
)

type RouteApp struct {
	Path    string   `json:"path"`
	Name    string   `json:"name"`
	Icon    string   `json:"icon"`
	Running bool     `json:"running"`
	Family  string   `json:"family,omitempty"`
	Aliases []string `json:"aliases,omitempty"`
}
type RouteAppPage struct {
	Apps         []RouteApp `json:"apps"`
	Total        int        `json:"total"`
	Loading      bool       `json:"loading,omitempty"`
	IconsPending bool       `json:"iconsPending,omitempty"`
}

// Never allow network paths, device namespaces, alternate streams, relative paths,
// command lines, or wildcard rules. Compare executable identities, not basenames.
func validRouteAppPath(p string) bool {
	if len(p) < 7 || len(p) > 4096 || !((p[0] >= 'A' && p[0] <= 'Z') || (p[0] >= 'a' && p[0] <= 'z')) || !strings.HasPrefix(p[1:], ":\\") || !strings.HasSuffix(strings.ToLower(p), ".exe") || strings.ContainsAny(p[3:], `/:*?"<>|`) || strings.IndexFunc(p, unicode.IsControl) >= 0 {
		return false
	}
	for _, s := range strings.Split(p[3:], `\`) {
		if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") {
			return false
		}
		n := strings.ToUpper(strings.SplitN(s, ".", 2)[0])
		if n == "CON" || n == "NUL" || n == "PRN" || n == "AUX" || n == "CONIN$" || n == "CONOUT$" || (len(n) == 4 && (strings.HasPrefix(n, "COM") || strings.HasPrefix(n, "LPT")) && n[3] >= '0' && n[3] <= '9') {
			return false
		}
	}
	return true
}

func appLabel(p string) string {
	i := strings.LastIndex(p, `\`)
	n := p[i+1:]
	if len(n) > 4 && strings.EqualFold(n[len(n)-4:], ".exe") {
		n = n[:len(n)-4]
	}
	return n
}

// MIB_TCPTABLE_OWNER_PID: DWORD count, then fixed-size rows of six DWORDs.
// Windows supplies address/port fields in network byte order. Only the *client*
// side of the exact observed connection is eligible; the server side belongs to us.
func appClientPID(table []byte, client, server netip.AddrPort) uint32 {
	if !client.IsValid() || !server.IsValid() || !client.Addr().Is4() || !server.Addr().Is4() || !client.Addr().IsLoopback() || !server.Addr().IsLoopback() || client.Port() == 0 || server.Port() == 0 || client == server || len(table) < 4 {
		return 0
	}
	rows := uint64(binary.LittleEndian.Uint32(table))
	if rows > uint64((len(table)-4)/24) {
		return 0
	}
	cp, sp := client.Addr().As4(), server.Addr().As4()
	var found uint32
	for i := 0; i < int(rows); i++ {
		r := table[4+i*24 : 4+(i+1)*24]
		if binary.LittleEndian.Uint32(r) != 5 || [4]byte(r[4:8]) != cp || binary.BigEndian.Uint16(r[8:10]) != client.Port() || [4]byte(r[12:16]) != sp || binary.BigEndian.Uint16(r[16:18]) != server.Port() {
			continue
		}
		pid := binary.LittleEndian.Uint32(r[20:24])
		if pid == 0 || (found != 0 && found != pid) {
			return 0
		}
		found = pid
	}
	return found
}

// Match only the four known Discord installations rooted in Windows' real
// LocalAppData. Recognize the older Squirrel and current Phoenix version layouts;
// other folders, executables, profiles, and channels remain separate.
func discordInstall(path, local string) (channel, dir, exe string) {
	if !validRouteAppPath(path) || local == "" || !validRouteAppPath(local+`\sentinel.exe`) {
		return "", "", ""
	}
	prefix := local + `\`
	if len(path) <= len(prefix) || !strings.EqualFold(path[:len(prefix)], prefix) {
		return "", "", ""
	}
	p := strings.Split(strings.ToLower(path[len(prefix):]), `\`)
	if len(p) < 3 || discordVersionDirectory(p[1]) == "" || !discordRelativeExe(p[2:]) {
		return "", "", ""
	}
	switch p[0] {
	case "discord", "discordptb", "discordcanary", "discorddevelopment":
	default:
		return "", "", ""
	}
	return p[0], p[1], p[len(p)-1]
}

func discordRouteFamily(path, local string) string {
	channel, _, exe := discordInstall(path, local)
	if channel == "" {
		return ""
	}
	if exe == channel+".exe" || discordHelperName(exe) {
		return channel
	}
	return ""
}

func discordCrashHelper(path, local string) bool {
	channel, _, exe := discordInstall(path, local)
	return channel != "" && (exe == "discordsystemhelper.exe" || exe == "crashpad_handler.exe")
}

func discordVersionDirectory(dir string) string {
	var v string
	if s, ok := strings.CutPrefix(dir, "app-"); ok {
		v = s
	} else if s, ok := strings.CutPrefix(dir, "phoenix-"); ok {
		v = s
	}
	if !validDiscordVersion(v) {
		return ""
	}
	return v
}

func validDiscordVersion(s string) bool {
	n := strings.Split(s, ".")
	if len(n) != 3 {
		return false
	}
	for _, v := range n {
		if len(v) == 0 || len(v) > 9 {
			return false
		}
		for _, b := range v {
			if b < '0' || b > '9' {
				return false
			}
		}
	}
	return true
}

func routeAppKey(path, local string) string {
	if root := steamRoot(path); root != "" {
		return "steam:" + root
	}
	if key := faceitProductKey(path, local); key != "" {
		return key
	}
	if family := discordRouteFamily(path, local); family != "" {
		return "discord:" + family
	}
	return strings.ToLower(path)
}

func sameRouteApp(a, b string) bool {
	if !validRouteAppPath(a) || !validRouteAppPath(b) {
		return false
	}
	return routeAppKey(a, routeLocalAppData()) == routeAppKey(b, routeLocalAppData())
}

func routeAppVersion(p string) string {
	i := strings.LastIndex(p, `\`)
	if i < 0 {
		return ""
	}
	p = p[:i]
	return discordVersionDirectory(strings.ToLower(p[strings.LastIndex(p, `\`)+1:]))
}

func routeAppPrefer(a, b RouteApp, family bool) bool {
	if family {
		// Prefer the actual app and its icon, never a separate media executable.
		aMedia, bMedia := isProductHelper(a.Path), isProductHelper(b.Path)
		if aMedia != bMedia {
			return !aMedia
		}
	}
	if a.Running != b.Running {
		return a.Running
	}
	if family {
		x, y := strings.Split(routeAppVersion(a.Path), "."), strings.Split(routeAppVersion(b.Path), ".")
		for i := 0; i < len(x) && i < len(y); i++ {
			m, n := strings.TrimLeft(x[i], "0"), strings.TrimLeft(y[i], "0")
			if len(m) != len(n) {
				return len(m) > len(n)
			}
			if m != n {
				return m > n
			}
		}
	}
	return a.Path < b.Path
}

func appPaged(base []RouteApp, saved []string, offset, limit int) RouteAppPage {
	return appPagedWithHome(base, saved, routeLocalAppData(), offset, limit)
}

func appPagedWithHome(base []RouteApp, saved []string, local string, offset, limit int) RouteAppPage {
	return appPagedQuery(base, saved, local, "", offset, limit)
}

func appPagedQuery(base []RouteApp, saved []string, local, query string, offset, limit int) RouteAppPage {
	query = strings.ToLower(strings.TrimSpace(query))
	set := make(map[string]RouteApp, len(base)+len(saved))
	byKey := make(map[string][]string)
	runningKey := map[string]bool{}
	preferred := make(map[string]bool, len(saved))
	for _, a := range base {
		if !validRouteAppPath(a.Path) {
			continue
		}
		k := routeAppKey(a.Path, local)
		byKey[k] = append(byKey[k], a.Path)
		runningKey[k] = runningKey[k] || a.Running
		b, ok := set[k]
		if !ok || routeAppPrefer(a, b, (strings.HasPrefix(k, "discord:") || strings.HasPrefix(k, "faceit:") || strings.HasPrefix(k, "steam:"))) {
			set[k] = a
		}
	}
	for _, p := range saved {
		if !validRouteAppPath(p) {
			continue
		}
		k := routeAppKey(p, local)
		preferred[k] = true
		a, ok := set[k]
		if !ok {
			a = RouteApp{Path: p, Name: appLabel(p)}
		} else if !strings.EqualFold(p, a.Path) {
			a.Aliases = append(a.Aliases, p)
		}
		set[k] = a
	}
	list := make([]RouteApp, 0, len(set))
	for k, a := range set {
		if family := productLabel(k); family != "" {
			a.Family = family
			a.Name = family
			a.Aliases = distinctPaths(a.Path, append(a.Aliases, byKey[k]...))
			a.Running = runningKey[k]
		}
		if query != "" && !strings.Contains(strings.ToLower(a.Name+" "+a.Path), query) {
			aliasMatch := false
			for _, alias := range a.Aliases {
				if strings.Contains(strings.ToLower(alias), query) {
					aliasMatch = true
					break
				}
			}
			if !aliasMatch {
				continue
			}
		}
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		pa, pb := preferred[routeAppKey(a.Path, local)], preferred[routeAppKey(b.Path, local)]
		if pa != pb {
			return pa
		}
		if a.Running != b.Running {
			return a.Running
		}
		x, y := strings.ToLower(a.Name), strings.ToLower(b.Name)
		if x != y {
			return x < y
		}
		return a.Path < b.Path
	})
	if limit <= 0 {
		limit = 40
	}
	if limit > 80 {
		limit = 80
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(list) {
		offset = len(list)
	}
	end := offset + limit
	if end > len(list) {
		end = len(list)
	}
	return RouteAppPage{Apps: list[offset:end], Total: len(list)}
}

// Parse only documented MS-SHLLINK LocalBasePath data. Never resolve network targets,
// environment links, icon resources, launcher parameters or shell commands.
func arLinkTarget(b []byte) string {
	const head = 76
	if len(b) < head+28 || len(b) > 262144 || binary.LittleEndian.Uint32(b) != head || !bytes.Equal(b[4:20], []byte{1, 20, 2, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46}) {
		return ""
	}
	f := binary.LittleEndian.Uint32(b[20:])
	if f&2 == 0 || f&(0x100|0x20) != 0 {
		return ""
	}
	pos := head
	if f&1 != 0 {
		pos += 2 + int(binary.LittleEndian.Uint16(b[pos:]))
	}
	if pos+28 > len(b) {
		return ""
	}
	l := b[pos:]
	u := func(i int) uint32 { return binary.LittleEndian.Uint32(l[i:]) }
	n, h := u(0), u(4)
	if n > uint32(len(l)) || h < 28 || h > n || u(8) != 1 {
		return ""
	}
	l = l[:n]
	read := func(at uint32, wide bool) (string, bool) {
		if at < h || at >= n {
			return "", false
		}
		left := l[at:]
		if wide {
			v := make([]uint16, 0, 32)
			for len(left) >= 2 && len(v) < 4096 {
				c := binary.LittleEndian.Uint16(left)
				if c == 0 {
					return string(utf16.Decode(v)), true
				}
				v = append(v, c)
				left = left[2:]
			}
			return "", false
		}
		end := bytes.IndexByte(left, 0)
		if end < 0 || end > 4096 {
			return "", false
		}
		for _, c := range left[:end] {
			if c >= 128 {
				return "", false
			}
		}
		return string(left[:end]), true
	}
	wide := h >= 36 && u(28) != 0 && u(32) != 0
	bo, so := u(16), u(24)
	if wide {
		bo, so = u(28), u(32)
	}
	base, ok := read(bo, wide)
	if !ok || base == "" {
		return ""
	}
	suffix, ok := read(so, wide)
	if !ok {
		return ""
	}
	p := base
	if suffix != "" {
		p = strings.TrimRight(base, `\`) + `\` + strings.TrimLeft(suffix, `\`)
	}
	if !validRouteAppPath(p) {
		return ""
	}
	return p
}

// A known Discord executable or its verified sibling media process only
// inherits a selected Discord channel, never a site rule or another app.
func discordMediaPolicy(owner, home string, saved []string, regularExe func(string) bool) bool {
	family := discordRouteFamily(owner, home)
	if family == "" || !regularExe(owner) {
		return false
	}
	channel, dir, exe := discordInstall(owner, home)
	if exe != channel+".exe" && !regularExe(home+`\`+channel+`\`+dir+`\`+channel+".exe") {
		return false
	}
	for _, p := range saved {
		if discordRouteFamily(p, home) == family {
			return true
		}
	}
	return false
}
