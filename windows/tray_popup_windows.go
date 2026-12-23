//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// TrackPopupMenu always exits after an activation. Use a small app-owned
// modeless tool window with real BUTTON children rather than re-open the menu,
// filter system input, or draw an inaccessible hit map. Keep the stock popup
// as a fallback on high contrast or resource failure.
const trToggleDone = 0x8000 + 76

var (
	trFocus      = trayUser.NewProc("SetFocus")
	trGetFocus   = trayUser.NewProc("GetFocus")
	trShow       = trayUser.NewProc("ShowWindow")
	trInvalidate = trayUser.NewProc("InvalidateRect")

	trText       = trayUser.NewProc("SetWindowTextW")
	trRectClient = trayUser.NewProc("GetClientRect")
	trGetKey     = trayUser.NewProc("GetKeyState")
)

type trPanel struct {
	h               uintptr
	style           *trStyle
	controls        map[uintptr]uintptr
	sequence        []uintptr
	ready, keyboard bool
	hot             uintptr
}

func (t *trayState) openPanel(pt trayPoint, dpi int32, flags uintptr, startup, available, connected bool) bool {
	s := trPanelStyle(dpi, t.icon)
	if s == nil {
		return false
	}
	_, m := trMonitorAt(pt)
	W := trayDip(224, dpi)
	pad := trayDip(2, dpi)
	rows := []trayActionItem{{trHeader, "Flaryo", false, false}}
	for _, r := range trayItems(connected, startup, available) {
		if r.id == trayActionQuit {
			rows = append(rows, trayActionItem{trDivider, "", false, false})
		}
		if r.id == trayActionConnect {
			r.enabled = t.actions.Toggle != nil
			r.label = trPanelConnection(connected, t.togglePending, t.wasConnected)
		}
		rows = append(rows, r)
	}
	height := func(id uintptr) int32 {
		switch id {
		case trHeader:
			return trayDip(41, dpi)
		case trDivider:
			return trayDip(9, dpi)
		}
		return trayDip(35, dpi)
	}
	H := 2 * pad
	for _, r := range rows {
		H += height(r.id)
	}
	x, y := pt.X, pt.Y
	if flags&8 != 0 {
		x -= W
	}
	if flags&0x20 != 0 {
		y -= H
	}
	if m.Work.R > m.Work.L && m.Work.B > m.Work.T {
		x = max(m.Work.L, min(x, m.Work.R-W))
		y = max(m.Work.T, min(y, m.Work.B-H))
	}
	module, _, _ := trayGetModule.Call(0)
	create := func(ex uintptr, class, title string, style uintptr, x, y, w, h int32, parent, id uintptr) uintptr {
		cls, caption := trayUTF16(class), trayUTF16(title)
		v, _, _ := trayCreateWindow.Call(ex, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(caption)), style, uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, module, 0)
		runtime.KeepAlive(cls)
		runtime.KeepAlive(caption)
		return v
	}
	h := create(0x88, "EmberlaneNotifyWindow", "Меню Flaryo", 0x82000000, x, y, W, H, t.window, 0)
	if h == 0 {
		s.close()
		return false
	}
	p := &trPanel{h: h, style: s, controls: map[uintptr]uintptr{}}
	t.popup = p
	yy := pad
	for _, r := range rows {
		s.newRow(r.id, r.label, r.enabled, r.checked)
		st := uintptr(0x5000000b) // WS_CHILD|WS_VISIBLE|BS_OWNERDRAW
		if !r.enabled {
			st |= 0x08000000
		} else {
			st |= 0x10000
			p.sequence = append(p.sequence, r.id)
		}
		cell := create(0, "BUTTON", r.label, st, pad, yy, W-2*pad, height(r.id), h, r.id)
		if cell == 0 {
			p.close(t, false)
			return false
		}
		p.controls[r.id] = cell
		if r.id == trayActionStartup {
			p.startupName()
		}
		yy += height(r.id)
	}
	trShow.Call(h, 5)
	trayForeground.Call(h)
	trFocus.Call(h)
	p.ready = true
	return true
}
func (p *trPanel) close(t *trayState, restore bool) {
	if t.popup != p {
		return
	}
	// Remove before DestroyWindow: deactivation and destroy messages are synchronous.
	t.popup = nil
	p.ready = false
	trayDestroyWindow.Call(p.h)
	p.style.close()
	if restore && t.shown {
		d := t.data()
		t.notify(3, &d)
	}
}
func (p *trPanel) changed(id uintptr) {
	if h := p.controls[id]; h != 0 {
		trInvalidate.Call(h, 0, 0)
	}
}
func (p *trPanel) label(id uintptr, text string) {
	row := p.style.rows[id]
	if row == nil || row.label == text {
		return
	}
	row.label = text
	row.name, _ = syscall.UTF16FromString(text)
	row.ms.Text = &row.name[0]
	row.ms.Length = uint32(len(row.name) - 1)
	trText.Call(p.controls[id], uintptr(unsafe.Pointer(&row.name[0])))
	p.changed(id)
}

// Real, named BUTTON children remain keyboard and screen-reader discoverable.
// The owner-drawn text stays short; the native accessible name exposes the toggle.
func (p *trPanel) startupName() {
	r := p.style.rows[trayActionStartup]
	status := "выключено"
	if r.checked {
		status = "включено"
	}
	name := trayUTF16("Запускать с Windows: " + status)
	trText.Call(p.controls[trayActionStartup], uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
}
func (p *trPanel) syncConnection(t *trayState) {
	c := t.actions.Connected != nil && t.actions.Connected()
	p.label(trayActionConnect, trPanelConnection(c, t.togglePending, t.wasConnected))
	p.style.icon = t.icon
	p.changed(trHeader)
	p.changed(trayActionConnect)
}
func (p *trPanel) apply(t *trayState, id uintptr) {
	row := p.style.rows[id]
	if row == nil || !row.enabled || t.popup != p {
		return
	}
	trPanelAction(id, func() {
		if t.togglePending || t.actions.Toggle == nil {
			return
		}
		t.wasConnected = t.actions.Connected != nil && t.actions.Connected()
		t.togglePending = true
		p.syncConnection(t)
		f, owner := t.actions.Toggle, t.window
		go func() { defer trayPostMessage.Call(owner, trToggleDone, 0, 0); f() }()
	}, func() {
		// Re-read the current user's own value; no optimistic fake checkmark.
		var err error
		row.checked, err = trApplyStartup(row.checked, startupEnabled, setStartup)
		p.startupName()
		if err != nil {
			p.label(trHeader, "Автозапуск не изменён")
		} else {
			p.label(trHeader, "Flaryo")
		}
		p.changed(id)
	}, func() { p.close(t, false) }, func() {
		if t.actions.Show != nil {
			go t.actions.Show()
		}
	}, t.requestQuit)
}
func (p *trPanel) message(t *trayState, msg uint32, w, l uintptr) (uintptr, bool) {
	if trPanelShouldDismiss(msg, w) {
		if p.ready {
			p.close(t, false)
		}
		return 0, true
	}
	switch msg {
	case 0x0111: // WM_COMMAND: only a matching native child's BN_CLICKED
		id := w & 0xffff
		if w>>16 == 0 && l != 0 && p.controls[id] == l {
			p.apply(t, id)
		}
		return 0, true
	case 0x002b: // WM_DRAWITEM: same painter and glyphs as the original.
		if l == 0 {
			return 0, false
		}
		m := *(*trDrawInfo)(unsafe.Pointer(l))
		id := uintptr(m.Ctrl)
		if m.Kind != 4 || p.controls[id] == 0 {
			return 0, false
		}
		m.Kind = 1
		m.ID = m.Ctrl
		if p.hot == id || p.keyboard && m.State&0x10 != 0 {
			m.State |= 1
		}
		if p.style.drawInfo(&m) {
			if id == trayActionStartup && p.style.rows[id].checked {
				// In addition to the original small switch, a distinct checkmark.
				rr := m.Rect
				rr.L = rr.R - trayDip(29, p.style.dpi)
				rr.R -= trayDip(8, p.style.dpi)
				old, _, _ := trSelect.Call(m.DC, p.style.bold)
				color, _, _ := trColor.Call(m.DC, p.style.palette.accent.bgr())
				mode, _, _ := trBgMode.Call(m.DC, 1)
				v := trayUTF16("✓")
				trDraw.Call(m.DC, uintptr(unsafe.Pointer(v)), 1, uintptr(unsafe.Pointer(&rr)), 0x20|4|2)
				runtime.KeepAlive(v)
				trBgMode.Call(m.DC, mode)
				trColor.Call(m.DC, color)
				trSelect.Call(m.DC, old)
			}
			return 1, true
		}
	case 0x14: // WM_ERASEBKGND
		var r trRectI
		trRectClient.Call(p.h, uintptr(unsafe.Pointer(&r)))
		trFill.Call(w, uintptr(unsafe.Pointer(&r)), p.style.brush)
		return 1, true
	}
	return 0, false
}

// Route only input already delivered to this application's own popup controls.
func (p *trPanel) pretranslate(t *trayState, m *trayMessage) bool {
	id := uintptr(0)
	for k, h := range p.controls {
		if h == m.Window {
			id = k
			break
		}
	}
	if id == 0 && m.Window != p.h {
		return false
	}
	if m.Message == 0x200 {
		if r := p.style.rows[id]; r == nil || !r.enabled {
			id = 0
		}
		if p.hot != id || p.keyboard {
			old := p.hot
			p.hot = id
			p.keyboard = false
			p.changed(old)
			p.changed(id)
		}
		return false
	}
	if m.Message != 0x100 && m.Message != 0x104 {
		return false
	}
	vk := m.WParam
	if vk == 0x1b {
		p.close(t, true)
		return true
	}
	if vk != 0x0d && vk != 0x20 && vk != 0x26 && vk != 0x28 && vk != 9 && vk != 0x24 && vk != 0x23 {
		return false
	}
	p.keyboard = true
	old := p.hot
	p.hot = 0
	p.changed(old)
	focus, _, _ := trGetFocus.Call()
	i := -1
	for j, a := range p.sequence {
		if p.controls[a] == focus {
			i = j
			break
		}
	}
	n := len(p.sequence)
	if n == 0 {
		return true
	}
	if vk == 0x0d || vk == 0x20 {
		if i >= 0 && m.LParam&(1<<30) == 0 {
			p.apply(t, p.sequence[i])
		}
		return true
	}
	backward := vk == 0x26
	if vk == 9 {
		v, _, _ := trGetKey.Call(0x10)
		backward = v&0x8000 != 0
	}
	if vk == 0x24 {
		i = 0
	} else if vk == 0x23 {
		i = n - 1
	} else if backward {
		if i < 0 {
			i = 0
		}
		i = (i - 1 + n) % n
	} else {
		i = (i + 1) % n
	}
	trFocus.Call(p.controls[p.sequence[i]])
	p.changed(p.sequence[i])
	return true
}
