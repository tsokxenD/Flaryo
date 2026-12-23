//go:build windows && amd64

package main

import (
	"syscall"
	"time"
)

// Out-of-context notifications only; no DLL is loaded into Chrome. They
// contain only HWND/WM metadata. No keystrokes, document values or page text.
var (
	ovHook       = ovUser.NewProc("SetWinEventHook")
	ovUnhook     = ovUser.NewProc("UnhookWinEvent")
	ovEventsProc = syscall.NewCallback(ovOnEvent)
)

const ovWakeMsg = 0x8000 + 0x435
const ovWorkerMsg = ovWakeMsg + 1

func ovOnEvent(h, event, window, object, child, thread, ms uintptr) uintptr {
	s := ovActive
	if s == nil || s.win == 0 {
		return 0
	}
	if event != 3 && (s.target == 0 || window != s.target) {
		return 0
	}
	// Location events (OBJID_WINDOW only); ignore document layout traffic.
	if event == 0x800b && int32(object) != 0 {
		return 0
	}
	if event == 0x8006 || event == 0x800c { // tab selection or top-level title change
		if event == 0x800c && int32(object) != 0 {
			return 0
		}
		s.recheckHint = true
		s.armed = false
		if event == 0x8006 {
			s.selectionHint = true
		}
	}
	if !s.wakePending {
		s.wakePending = true
		trayPostMessage.Call(s.win, ovWakeMsg, 0, 0)
	}
	return 0
}
func ovInstall(ev, pid uintptr) uintptr {
	h, _, _ := ovHook.Call(ev, ev, 0, ovEventsProc, pid, 0, 2) // OUTOFCONTEXT | SKIPOWNPROCESS
	return h
}
func (s *ovState) clearHooks() {
	for _, h := range s.localHooks {
		if h != 0 {
			ovUnhook.Call(h)
		}
	}
	s.localHooks = nil
}
func (s *ovState) setHooks(pid uint32) {
	s.clearHooks()
	if pid != 0 {
		for _, ev := range []uintptr{0x8006, 0x800b, 0x800c} {
			s.localHooks = append(s.localHooks, ovInstall(ev, uintptr(pid)))
		}
	}
}
func (s *ovState) hintedTick() {
	s.wakePending = false
	if s.recheckHint {
		s.recheckHint = false
		hard := s.selectionHint
		s.selectionHint = false
		if since := time.Since(s.hintAt); hard || since > 90*time.Millisecond {
			s.hintAt = time.Now()
			s.turn++
			s.noProof(s.hintAt, hard)
			s.last = time.Time{}
			s.label()
			ovInvalidate.Call(s.win, 0, 0)
		}
	}
	s.tick()
}
