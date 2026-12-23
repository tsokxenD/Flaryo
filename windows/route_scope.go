package main

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"sort"
	"strings"
)

// A plain name is exact as before. A leading '*.' is an explicit request
// for the named site AND its own dot-boundary subdomains, never third parties.
func siteScope(raw string) (Rule, error) {
	raw = strings.TrimSpace(raw)
	sub := strings.HasPrefix(raw, "*.")
	if sub {
		raw = strings.TrimPrefix(raw, "*.")
		if strings.ContainsAny(raw, "/*:?#") {
			return Rule{}, errors.New("Для поддоменов укажи только *.example.org.")
		}
	}
	h, e := normalizeRule(raw)
	return Rule{Host: h, Subdomains: sub}, e
}
func (a *application) setSiteScope(raw string, add bool) error {
	want, e := siteScope(raw)
	if e != nil {
		return e
	}
	return a.edit(func(c *Settings) error {
		for i, r := range c.Rules {
			if r.Host != want.Host {
				continue
			}
			if add {
				if want.Subdomains {
					c.Rules[i].Subdomains = true
				}
				return nil
			}
			if r.Subdomains != want.Subdomains {
				return errors.New("Правило изменилось. Обнови список.")
			}
			c.Rules = append(c.Rules[:i], c.Rules[i+1:]...)
			return nil
		}
		if add {
			c.Rules = append(c.Rules, want)
			sort.Slice(c.Rules, func(i, j int) bool { return c.Rules[i].Host < c.Rules[j].Host })
		}
		return nil
	})
}

// FACEIT's regular client only. Handles a selected launcher and app-X.Y.Z
// siblings inside one per-user product directory. Do not include services,
// arbitrary executable names or the separate anti-cheat installation.
func faceitProductKey(path, local string) string {
	if local == "" || !validRouteAppPath(path) || !validRouteAppPath(local+`\probe.exe`) {
		return ""
	}
	p, h := strings.ToLower(path), strings.ToLower(local)+`\`
	if !strings.HasPrefix(p, h) {
		return ""
	}
	dirs := strings.Split(strings.TrimPrefix(p, h), `\`)
	root := "local"
	if len(dirs) > 1 && dirs[0] == "programs" {
		root = "programs"
		dirs = dirs[1:]
	}
	if (len(dirs) != 2 && len(dirs) != 3) || dirs[0] != "faceit" || dirs[len(dirs)-1] != "faceit.exe" {
		return ""
	}
	if len(dirs) == 3 && (!strings.HasPrefix(dirs[1], "app-") || !validDiscordVersion(strings.TrimPrefix(dirs[1], "app-"))) {
		return ""
	}
	return "faceit:" + root
}

// This is a projection of the user's saved direct rules, not another setting
// or a catalogue search. A selected client can outlive the particular app-X.Y.Z
// executable after an update; use the same identity as the native router.
func (c Settings) faceitAppSelected(local string) bool {
	for _, path := range c.DirectApps {
		if faceitProductKey(path, local) != "" {
			return true
		}
	}
	return false
}

// Only product-bundled web renderers (not a shared system WebView2 runtime)
// can inherit a selected app. All intermediate processes must be the product
// itself or known renderer helpers under the selected installation directory.
func embeddedHelper(owner, selected string) bool {
	if !validRouteAppPath(owner) || !validRouteAppPath(selected) {
		return false
	}
	base := strings.ToLower(selected[:strings.LastIndex(selected, `\`)+1])
	op := strings.ToLower(owner)
	if len(base) <= 3 || !strings.HasPrefix(op, base) {
		return false
	}
	name := strings.ToLower(appLabel(owner))
	app := strings.ToLower(appLabel(selected))
	switch name {
	case "qtwebengineprocess", "cef_subprocess", "cefsharp.browsersubprocess", "cefsharp.browsersubprocess.core":
		return true
	}
	return name == app+" helper" || name == app+"helper" || name == app+"webhelper" || name == app+"-web-helper"
}

type ownerProcess struct {
	Path   string
	Parent uint32
	Born   uint64
}

// Lookup supplies image path and creation time from a single OS process handle
// and parent PID from a bounded process snapshot. No process control or hooks.
func scopedRenderer(pid uint32, path string, allow []string, lookup func(uint32) (ownerProcess, bool), same func(string, string) bool) bool {
	for _, anchor := range allow {
		if !embeddedHelper(path, anchor) {
			continue
		}
		child, ok := lookup(pid)
		if !ok || !same(child.Path, path) || child.Born == 0 {
			continue
		}
		seen := map[uint32]bool{pid: true}
		for depth := 0; depth < 6; depth++ {
			if child.Parent == 0 || seen[child.Parent] || !embeddedHelper(child.Path, anchor) {
				break
			}
			seen[child.Parent] = true
			parent, ok := lookup(child.Parent)
			if !ok || parent.Born == 0 || parent.Born >= child.Born {
				break
			}
			if same(parent.Path, anchor) {
				return true
			}
			child = parent
		}
	}
	return false
}

// MIB_TCP6ROW_OWNER_PID: only the established client's exact local/remote tuple.
// Some applications connect to a tcp4-only listener using a dual-stack socket:
// Windows can report their client row as ::ffff:127.0.0.1 in the IPv6 table.
func appClientPID6(table []byte, c, s netip.AddrPort) uint32 {
	if !c.IsValid() || !s.IsValid() || !c.Addr().Unmap().IsLoopback() || !s.Addr().Unmap().IsLoopback() || c.Port() == 0 || s.Port() == 0 || (c.Addr().Unmap() == s.Addr().Unmap() && c.Port() == s.Port()) || len(table) < 4 {
		return 0
	}
	n := uint64(binary.LittleEndian.Uint32(table))
	if n > uint64((len(table)-4)/56) {
		return 0
	}
	var found uint32
	for i := 0; i < int(n); i++ {
		r := table[4+i*56 : 4+(i+1)*56]
		if binary.LittleEndian.Uint32(r[48:52]) != 5 || binary.BigEndian.Uint16(r[20:22]) != c.Port() || binary.BigEndian.Uint16(r[44:46]) != s.Port() || binary.LittleEndian.Uint32(r[16:20]) != 0 || binary.LittleEndian.Uint32(r[40:44]) != 0 {
			continue
		}
		if netip.AddrFrom16([16]byte(r[:16])).Unmap() != c.Addr().Unmap() || netip.AddrFrom16([16]byte(r[24:40])).Unmap() != s.Addr().Unmap() {
			continue
		}
		pid := binary.LittleEndian.Uint32(r[52:56])
		if pid == 0 || (found != 0 && found != pid) {
			return 0
		}
		found = pid
	}
	return found
}

// A saved FACEIT launcher/older app-* binary may not be the running parent
// of Qt/CEF's network helper. Identify the expected main EXE from the helper's
// actual version directory; ancestry, on-disk identity and TCP ownership still
// have to be proved separately. Never accept arbitrary sibling executables.
func runtimeFaceitAnchor(owner, local string) string {
	if local == "" || !validRouteAppPath(owner) || !validRouteAppPath(local+`\probe.exe`) {
		return ""
	}
	pre := local + `\`
	if len(owner) <= len(pre) || !strings.EqualFold(pre, owner[:len(pre)]) {
		return ""
	}
	dirs := strings.Split(owner[len(pre):], `\`)
	base := 0
	if strings.EqualFold(dirs[0], "Programs") {
		base = 1
	}
	if len(dirs) < base+3 || !strings.EqualFold(dirs[base], "FACEIT") {
		return ""
	}
	v, ok := strings.CutPrefix(strings.ToLower(dirs[base+1]), "app-")
	if !ok || !validDiscordVersion(v) {
		return ""
	}
	anchor := owner[:len(pre)] + strings.Join(dirs[:base+2], `\`) + `\FACEIT.exe`
	if !embeddedHelper(owner, anchor) {
		return ""
	}
	return anchor
}

func rendererAnchors(owner string, selected []string, local string) []string {
	var out []string
	anchor := runtimeFaceitAnchor(owner, local)
	key := ""
	if anchor != "" {
		key = faceitProductKey(anchor, local)
	}
	for _, path := range selected {
		if embeddedHelper(owner, path) {
			out = append(out, path)
		}
		if key != "" && faceitProductKey(path, local) == key {
			if path != anchor {
				out = append(out, anchor)
			}
			key = "" // At most one inferred candidate per socket.
		}
	}
	return out
}
