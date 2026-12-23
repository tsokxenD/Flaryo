package main

import (
	"crypto/sha256"
	"strings"
)

type ovPageKey [32]byte

func ovFingerprint(raw string) ovPageKey {
	if raw == "" {
		return ovPageKey{}
	}
	return sha256.Sum256([]byte(raw))
}
func ovReloadName(n string) bool {
	n = strings.ToLower(strings.Trim(strings.TrimSpace(n), ".…。"))
	switch n {
	case "reload", "reload this page", "reload page", "refresh", "refresh this page", "обновить", "обновить страницу", "обновить эту страницу", "перезагрузить", "перезагрузить страницу", "перезагрузить эту страницу":
		return true
	}
	return false
}

// The caller performs one final preflight at Invoke; never retry a command whose
// result is uncertain (it may already have been dispatched by the provider).
func ovAfterCommit(commit func() error, ready func() bool, invoke func() bool) (changed, requested bool) {
	if commit() != nil {
		return
	}
	changed = true
	if ready() {
		requested = invoke()
	}
	return
}

// An earlier snapshot existed but was lost or belongs to a different selected tab:
// cancel even when two tabs have an identical URL. Without a snapshot only the
// exact-domain rule may be saved; an automatic reload is not authorized.
func ovPermitToggle(token uint64, same bool) bool { return token == 0 || same }
