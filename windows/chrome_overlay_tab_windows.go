//go:build windows && amd64

package main

import (
	"time"
	"unsafe"
)

// COM pointers stay in the single worker apartment. The window thread only
// holds opaque sequence numbers tied to a previously displayed result.
type ovTabRecord struct {
	token, turn uint64
	win         uintptr
	pid         uint32
	page        ovPageKey
	node        *ovCom
	at          time.Time
}

func (r *ovReader) forgetTabs() {
	for i := range r.tabs {
		r.tabs[i].node.release()
		r.tabs[i] = ovTabRecord{}
	}
	r.strip.release()
	r.strip = nil
}
func (r *ovReader) record(w uintptr, pid uint32, turn uint64, key ovPageKey, force bool) uint64 {
	now := time.Now()
	if t := r.tabs[r.seq%3]; t.node != nil && t.win == w && t.pid == pid && t.turn == turn && t.page == key && now.Sub(t.at) < 2*time.Second && !force {
		return t.token
	}
	// If tab UIA unsupported, retry lazily instead of searching the tree on each field poll.
	if r.noTabWin == w && now.Before(r.nextTab) {
		return 0
	}
	node := r.selectedTab(w, pid)
	if node == nil {
		r.noTabWin = w
		r.nextTab = now.Add(2 * time.Second)
		return 0
	}
	if ovFingerprint(r.address(w, pid)) != key {
		node.release()
		return 0
	}
	r.noTabWin = 0
	r.seq++
	i := r.seq % 3
	r.tabs[i].node.release()
	r.tabs[i] = ovTabRecord{r.seq, turn, w, pid, key, node, now}
	return r.seq
}
func (r *ovReader) bound(q ovRequest) *ovCom {
	t := r.tabs[q.token%3]
	if q.token == 0 || t.token != q.token || t.node == nil || t.win != q.window || t.pid != q.pid || t.turn != q.turn || t.page != q.page || time.Since(t.at) > 5*time.Second {
		return nil
	}
	t.node.call(1)
	return t.node // caller's own COM ref
}
func (r *ovReader) resolveStrip(root *ovCom, w uintptr, pid uint32) *ovCom {
	if r.strip != nil && r.strip.num(ovPIDSlot) == int32(pid) {
		return r.strip
	}
	r.strip.release()
	r.strip = nil
	for _, cls := range []string{"TabStrip", "TabStripRegionView", "VerticalTabStripRegionView"} {
		cond := ovClassCondition(r.automation, cls)
		if cond == nil {
			continue
		}
		var s *ovCom
		ok := root.call(5, 4, uintptr(unsafe.Pointer(cond)), uintptr(unsafe.Pointer(&s)))
		cond.release()
		if !ok || s == nil {
			continue
		}
		if s.num(ovOffscreenSlot) == 0 && r.nativeBranch(root, s, w, pid, true) {
			r.strip = s
			return s
		}
		s.release()
	}
	return nil
}
