//go:build windows

package main

import (
	"time"
	"unsafe"
)

const dashAnimationTimer = 0x454c97

var dashTimerStart = userDash.NewProc("SetTimer")
var dashTimerStop = userDash.NewProc("KillTimer")
var dashRectGet = userDash.NewProc("GetWindowRect")
var dashWindowDPI = userDash.NewProc("GetDpiForWindow")

type dashShapeAnim struct {
	from, to dashBox
	start    time.Time
	active   bool
}

func dashBoundsForWindow(h uintptr, compact bool, explicitDPI int) dashBox {
	var m dashNativeMonitorInfo
	m.Size = uint32(unsafe.Sizeof(m))
	mon, _, _ := dashMonitor.Call(h, 2)
	if mon != 0 {
		dashMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&m)))
	}
	dpi := explicitDPI
	if dpi == 0 && h != 0 && dashWindowDPI.Find() == nil {
		v, _, _ := dashWindowDPI.Call(h)
		dpi = int(v)
	}
	if dpi == 0 && mon != 0 && trMonDpi.Find() == nil {
		var x, y uint32
		if r, _, _ := trMonDpi.Call(mon, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y))); int32(r) == 0 {
			dpi = int(x)
		}
	}
	return dashBoundedBounds(dashBox{int(m.Work.Left), int(m.Work.Top), int(m.Work.Right - m.Work.Left), int(m.Work.Bottom - m.Work.Top)}, dpi, compact)
}
func dashboardNowBox(h uintptr) (dashBox, bool) {
	var r dashNativeRect
	ok, _, _ := dashRectGet.Call(h, uintptr(unsafe.Pointer(&r)))
	return dashBox{int(r.Left), int(r.Top), int(r.Right - r.Left), int(r.Bottom - r.Top)}, ok != 0 && r.Right > r.Left && r.Bottom > r.Top
}
func dashboardPlace(h uintptr, b dashBox) {
	dashSetPos.Call(h, 0, uintptr(b.X), uintptr(b.Y), uintptr(b.W), uintptr(b.H), 0x14)
} // SWP_NOZORDER | SWP_NOACTIVATE
func (s *dashboardHook) stopFrame(h uintptr) {
	if s.frame.active {
		dashTimerStop.Call(h, dashAnimationTimer)
		s.frame.active = false
	}
}
func (s *dashboardHook) finishFrame(h uintptr) {
	if s.frame.active {
		b := s.frame.to
		s.stopFrame(h)
		dashboardPlace(h, b)
		s.noteSettled()
	}
}
func (s *dashboardHook) tickFrame(h uintptr) {
	if !s.frame.active {
		return
	}
	t := float64(time.Since(s.frame.start)) / float64(420*time.Millisecond)
	if t >= 1 {
		s.finishFrame(h)
		return
	}
	dashboardPlace(h, dashTween(s.frame.from, s.frame.to, t))
}
func dashMotionAllowed() bool {
	var enabled int32
	ok, _, _ := dashParameters.Call(0x1042, 0, uintptr(unsafe.Pointer(&enabled)), 0)
	return ok != 0 && enabled != 0 && !trHighContrast()
}
func (s *dashboardHook) shape(h uintptr, compact, reduce bool) {
	s.stopFrame(h)
	if v, _, _ := dashIconic.Call(h); v != 0 {
		s.pendingShape = true
		return
	}
	s.pendingShape = false
	to := dashBoundsForWindow(h, compact, 0)
	from, ok := dashboardNowBox(h)
	if !ok || to == from || s.moving || reduce || !dashMotionAllowed() {
		dashboardPlace(h, to)
		s.noteSettled()
		return
	}
	s.frame = dashShapeAnim{from: from, to: to, start: time.Now(), active: true}
	if v, _, _ := dashTimerStart.Call(h, dashAnimationTimer, 16, 0); v == 0 {
		s.finishFrame(h)
	}
}
func (d *dashboardWindow) setSetupMode(compact, reduce bool) {
	d.mu.Lock()
	old := d.compact
	d.compact = compact
	v := d.view
	d.mu.Unlock()
	if old == compact || v == nil {
		return
	}
	v.Dispatch(func() {
		d.mu.Lock()
		ok := !d.finished && d.view == v && d.compact == compact
		d.mu.Unlock()
		if !ok {
			return
		}
		h := uintptr(v.Window())
		if s, found := dashHooks.Load(h); found {
			s.(*dashboardHook).shape(h, compact, reduce)
		} else {
			dashboardPlace(h, dashBoundsForWindow(h, compact, 0))
		}
	})
}

// Notify only after the final native SetWindowPos on this same HWND. Events
// contain layout state only, never a URL or a browser scripting capability.
func (s *dashboardHook) noteSettled() {
	if s.eval == nil {
		return
	}
	s.d.mu.Lock()
	compact := s.d.compact
	s.d.mu.Unlock()
	if compact {
		s.eval("window.dispatchEvent(new CustomEvent('emberlane:shape',{detail:{compact:true}}))")
	} else {
		s.eval("window.dispatchEvent(new CustomEvent('emberlane:shape',{detail:{compact:false}}))")
	}
}
