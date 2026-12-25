package main

import (
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strings"
)

const localBypass = "<local>;localhost;127.0.0.1;[::1]"

func nativeSiteBypass(rules []Rule) string {
	// WinINet/Chromium manual proxy exceptions are resolved BEFORE a proxy TCP
	// connection. Never infer CDN/registrable domains from a page, or put an
	// app's service domains here: this list is intentionally system-wide.
	names := map[string]bool{}
	for _, r := range rules {
		h, e := hostName(r.Host)
		if e != nil || h != r.Host {
			continue
		}
		names[h] = true
		if r.Subdomains {
			names["*."+h] = true
		}
	}
	keys := make([]string, 0, len(names))
	for k := range names {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(localBypass)
	for _, k := range keys {
		if b.Len()+1+len(k) > 30000 {
			continue
		}
		b.WriteByte(';')
		b.WriteString(k)
	}
	return b.String() // overflow still gets strict direct service at the relay
}
func (p *proxyOwnership) effectiveBypass() string {
	if p.bypass == "" {
		return localBypass
	}
	return p.bypass
}
func (p *proxyOwnership) storeJournal(j systemProxyJournal) error {
	b, e := json.Marshal(j)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(p.dir, "proxy-journal-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return atomicSettingsReplace(f.Name(), p.journalPath())
}
func (p *proxyOwnership) setSites(rules []Rule) error {
	next := nativeSiteBypass(rules)
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.owned || next == p.effectiveBypass() {
		p.bypass = next
		return nil
	}
	previous := p.installedOwner
	have, e := p.read()
	if e != nil {
		return e
	}
	if !sameProxyOwner(have, previous) {
		p.enabled = false
		p.message = "Настройки прокси изменены другой программой."
		return errors.New(p.message)
	}
	raw, e := os.ReadFile(p.journalPath())
	if e != nil {
		return e
	}
	var j systemProxyJournal
	if json.Unmarshal(raw, &j) != nil || j.Version != 1 || j.Owner != previous {
		return errors.New("Не удалось подтвердить сохранённые настройки Windows.")
	}
	target := previous
	target.Bypass = next
	j.Previous = &previous
	j.Owner = target
	// Journal accepts only the two known states of this specific edit. A crash
	// before or after WinINet broadcasts can recover the same original settings.
	if e = p.storeJournal(j); e != nil {
		return e
	}
	e = p.write(target)
	have, re := p.read()
	if re == nil && sameProxyOwner(have, target) {
		p.bypass = next
		p.installedOwner = target
		p.enabled = true
		p.message = ""
		return nil
	}
	if re == nil && sameProxyOwner(have, previous) {
		j.Previous = nil
		j.Owner = previous
		if x := p.storeJournal(j); x != nil {
			return x
		}
	}
	if e != nil {
		return e
	}
	if re != nil {
		return re
	}
	return errors.New("Windows не подтвердил изменение списка прямых сайтов.")
}
