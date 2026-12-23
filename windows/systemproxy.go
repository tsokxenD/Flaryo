package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type systemProxyConfig struct {
	Flags   uint32
	Server  string
	Bypass  string
	AutoURL string
}
type systemProxyJournal struct {
	Version int
	Owner   systemProxyConfig
	Prior   systemProxyConfig
}

type proxyOwnership struct {
	mu            sync.Mutex
	dir           string
	owned         bool
	enabled       bool
	message       string
	activeAddr    string
	readOverride  func() (systemProxyConfig, error)
	writeOverride func(systemProxyConfig) error
}

func (p *proxyOwnership) read() (systemProxyConfig, error) {
	if p.readOverride != nil {
		return p.readOverride()
	}
	return readSystemProxy()
}
func (p *proxyOwnership) write(v systemProxyConfig) error {
	if p.writeOverride != nil {
		return p.writeOverride(v)
	}
	return writeSystemProxy(v)
}
func (p *proxyOwnership) snapshot() (bool, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.enabled, p.message
}
func (p *proxyOwnership) owns() bool          { v, _ := p.snapshot(); return v }
func (p *proxyOwnership) journalPath() string { return filepath.Join(p.dir, "proxy-restore-v1.json") }
func (p *proxyOwnership) activate(addr string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.owned {
		return nil
	}
	host, port, e := net.SplitHostPort(addr)
	if e != nil || host != "127.0.0.1" || port == "" {
		return errors.New("Некорректный адрес системного прокси.")
	}
	if e = p.restoreLocked(); e != nil {
		p.message = e.Error()
		return e
	}
	prior, e := p.read()
	if e != nil {
		p.message = e.Error()
		return e
	}
	if prior.Server == addr && prior.Flags&2 != 0 {
		return errors.New("Этот адрес уже назначен Windows.")
	}
	owner := systemProxyConfig{Flags: 2, Server: addr, Bypass: "<local>;localhost;127.0.0.1;[::1]"}
	j := systemProxyJournal{1, owner, prior}
	b, e := json.Marshal(j)
	if e != nil {
		return e
	}
	if e = os.WriteFile(p.journalPath(), b, 0600); e != nil {
		return fmt.Errorf("Не удалось сохранить прежние настройки Windows.")
	}
	if e = p.write(owner); e != nil {
		r := p.restoreLocked()
		p.message = e.Error()
		if r != nil {
			p.message = r.Error()
			return r
		}
		return e
	}
	have, e := p.read()
	if e != nil || !sameProxyOwner(have, owner) {
		_ = p.restoreLocked()
		p.message = "Windows не подтвердил настройку; возможно, прокси управляется организацией."
		return errors.New(p.message)
	}
	p.owned = true
	p.enabled = true
	p.activeAddr = addr
	p.message = ""
	return nil
}
func sameProxyOwner(got, want systemProxyConfig) bool {
	return got.Flags&2 != 0 && got.Flags&12 == 0 && strings.EqualFold(strings.TrimSpace(got.Server), want.Server) &&
		strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(got.Bypass), ";"), strings.TrimSuffix(want.Bypass, ";")) && got.AutoURL == ""
}
func (p *proxyOwnership) restoreLocked() error {
	f, e := os.Open(p.journalPath())
	if errors.Is(e, os.ErrNotExist) {
		p.owned = false
		p.enabled = false
		p.activeAddr = ""
		return nil
	}
	if e != nil {
		return errors.New("Не могу прочитать сохранённые настройки прокси Windows.")
	}
	var j systemProxyJournal
	e = json.NewDecoder(f).Decode(&j)
	f.Close()
	if e != nil || j.Version != 1 {
		return errors.New("Файл восстановления прокси повреждён; настройки Windows не менялись.")
	}
	h, _, e := net.SplitHostPort(j.Owner.Server)
	if e != nil || h != "127.0.0.1" || j.Owner.Flags != 2 {
		return errors.New("Файл восстановления прокси не прошёл проверку.")
	}
	have, e := p.read()
	if e != nil {
		return e
	}
	if sameProxyOwner(have, j.Owner) {
		if e = p.write(j.Prior); e != nil {
			return e
		}
		check, e := p.read()
		if e != nil {
			return e
		}
		if check.Flags != j.Prior.Flags || check.Server != j.Prior.Server || check.Bypass != j.Prior.Bypass || check.AutoURL != j.Prior.AutoURL {
			return errors.New("Windows не подтвердил восстановление прежнего прокси.")
		}
	} else if strings.EqualFold(strings.TrimSpace(have.Server), j.Owner.Server) && have.Flags&2 != 0 {
		// Detect a later external edit or policy. Do not overwrite it.
		p.owned = false
		p.enabled = false
		return errors.New("Настройки прокси были изменены извне. Emberlane не перезаписал их.")
	}
	p.enabled = false
	p.owned = false
	p.activeAddr = ""
	if e = os.Remove(p.journalPath()); e != nil && !errors.Is(e, os.ErrNotExist) {
		return e
	}
	return nil
}
func (p *proxyOwnership) deactivate() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enabled = false
	if e := p.restoreLocked(); e != nil {
		p.message = e.Error()
		return e
	}
	p.message = ""
	return nil
}
func (p *proxyOwnership) inspect() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.owned {
		return
	}
	c, e := p.read()
	owner := systemProxyConfig{Flags: 2, Server: p.activeAddr, Bypass: "<local>;localhost;127.0.0.1;[::1]"}
	if e != nil || !sameProxyOwner(c, owner) {
		p.enabled = false
		p.message = "Другая программа изменила настройки прокси Windows."
		return
	}
	p.enabled = true
	p.message = ""
}
