//go:build windows

package main

import (
	_ "embed"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

//go:embed assets/tray-off.ico
var trayBundle []byte

//go:embed assets/tray-on.ico
var trayOnBundle []byte

//go:embed assets/tray-starting.ico
var trayStartingBundle []byte
var trayVisual atomic.Uint32

func noteTrayConnectionState(state uint32) {
	if old := trayVisual.Swap(state); old == state {
		return
	}
	traySingleton.Lock()
	h := trayHandle
	traySingleton.Unlock()
	if h != 0 {
		trayPostMessage.Call(h, trayWMVisual, 0, 0)
	}
}

var (
	trSetInfo    = trayUser.NewProc("SetMenuInfo")
	trInsert     = trayUser.NewProc("InsertMenuItemW")
	trDraw       = trayUser.NewProc("DrawTextW")
	trIconEx     = trayUser.NewProc("DrawIconEx")
	trCreateFont = dashGDI.NewProc("CreateFontW")
	trColor      = dashGDI.NewProc("SetTextColor")
	trBgMode     = dashGDI.NewProc("SetBkMode")
	trData       = dashGDI.NewProc("SetDIBitsToDevice")
	trSelect     = dashGDI.NewProc("SelectObject")
	trDelete     = dashGDI.NewProc("DeleteObject")
	trFill       = trayUser.NewProc("FillRect")
	trRect       = trayShell.NewProc("Shell_NotifyIconGetRect")
	trMonitor    = trayUser.NewProc("MonitorFromPoint")
	trMonInfo    = trayUser.NewProc("GetMonitorInfoW")
	trMonDpi     = syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")
	trDpiContext = trayUser.NewProc("SetThreadDpiAwarenessContext")
)

type trRectI struct{ L, T, R, B int32 }
type trMonitorData struct {
	Size         uint32
	Bounds, Work trRectI
	Flags        uint32
}
type trIconId struct {
	Size   uint32
	Window uintptr
	ID     uint32
	GUID   [16]byte
}
type trMenuInfo struct {
	Size, Mask, Style, Max uint32
	Brush                  uintptr
	Help                   uint32
	Data                   uintptr
}
type trMii struct {
	Size, Mask, Type, State, ID uint32
	Sub, Check, Uncheck, Data   uintptr
	Text                        *uint16
	Chars                       uint32
	Bitmap                      uintptr
}
type trMSAA struct {
	Signature, Length uint32
	Text              *uint16
}
type trMeasure struct {
	Kind, Ctrl, ID, Width, Height uint32
	Data                          uintptr
}
type trDrawInfo struct {
	Kind, Ctrl, ID, Action, State uint32
	Window, DC                    uintptr
	Rect                          trRectI
	Data                          uintptr
}
type trBitmap struct {
	Size               uint32
	Width, Height      int32
	Planes, Bits       uint16
	Compression, Bytes uint32
	X, Y               int32
	Used, Important    uint32
	Table              uint32
}

const trHeader uintptr = 105
const trDivider uintptr = 106

type trRow struct {
	id               uintptr
	label            string
	checked, enabled bool
	ms               trMSAA
	name             []uint16
}
type trStyle struct {
	palette           trayPalette
	dpi               int32
	rows              map[uintptr]*trRow
	brush, font, bold uintptr
	icon              uintptr
}

func trHighContrast() bool {
	var c struct {
		Size, Flags uint32
		Name        *uint16
	}
	c.Size = uint32(unsafe.Sizeof(c))
	ok, _, _ := dashParameters.Call(0x42, uintptr(c.Size), uintptr(unsafe.Pointer(&c)), 0)
	return ok != 0 && c.Flags&1 != 0
}
func trMonitorAt(pt trayPoint) (uintptr, trMonitorData) {
	v := uint64(uint32(pt.X)) | uint64(uint32(pt.Y))<<32
	mon, _, _ := trMonitor.Call(uintptr(v), 2)
	m := trMonitorData{}
	m.Size = uint32(unsafe.Sizeof(m))
	if mon != 0 {
		trMonInfo.Call(mon, uintptr(unsafe.Pointer(&m)))
	}
	return mon, m
}
func trAnchor(t *trayState, wp uintptr, v4 bool) (trayPoint, int32, uintptr) {
	var p trayPoint
	var rr trRectI
	id := trIconId{Window: t.window, ID: 1}
	id.Size = uint32(unsafe.Sizeof(id))
	if trRect.Find() == nil {
		rc, _, _ := trRect.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&rr)))
		if int32(rc) == 0 && rr.R > rr.L && rr.B > rr.T {
			p = trayPoint{X: (rr.L + rr.R) / 2, Y: (rr.T + rr.B) / 2}
		}
	}
	if rr.R <= rr.L || rr.B <= rr.T {
		if v4 {
			p = trayPoint{int32(int16(wp & 0xffff)), int32(int16((wp >> 16) & 0xffff))}
		}
		if !v4 || p.X == -1 && p.Y == -1 {
			trayCursor.Call(uintptr(unsafe.Pointer(&p)))
		}
	}
	mon, m := trMonitorAt(p)
	var x, y uint32
	dpi := int32(96)
	if mon != 0 && trMonDpi.Find() == nil {
		rc, _, _ := trMonDpi.Call(mon, 0, uintptr(unsafe.Pointer(&x)), uintptr(unsafe.Pointer(&y)))
		if int32(rc) == 0 && x >= 72 && x <= 768 {
			dpi = int32(x)
		}
	}
	flags := uintptr(0x100 | 0x80 | 0x2)
	if p.X > (m.Work.L+m.Work.R)/2 {
		flags |= 8
	}
	if p.Y > (m.Work.T+m.Work.B)/2 {
		flags |= 0x20
		if rr.B > rr.T {
			p.Y = rr.T - 2
		}
	} else if rr.B > rr.T {
		p.Y = rr.B + 2
	}
	return p, dpi, flags
}
func (t *trayState) refreshIcon(dpi int32) {
	size := int(trayDip(16, dpi))
	state := trayVisual.Load()
	if size == t.iconSize && state == t.iconState {
		return
	}
	bundle := trayBundle
	if state == 2 {
		bundle = trayOnBundle
	} else if state == 1 {
		bundle = trayStartingBundle
	}
	bin := trayIconFrame(bundle, size)
	if len(bin) == 0 {
		return
	}
	icon, _, _ := trayCreateIcon.Call(uintptr(unsafe.Pointer(&bin[0])), uintptr(len(bin)), 1, 0x30000, uintptr(size), uintptr(size), 0)
	runtime.KeepAlive(bin)
	if icon == 0 {
		return
	}
	prev := t.icon
	if t.shown {
		d := t.data()
		d.Flags = 2 | 4 | 0x80
		tip, _ := syscall.UTF16FromString(trayVisualTip(state))
		copy(d.Tip[:], tip)
		d.Icon = icon
		if !t.notify(1, &d) {
			trayDestroyIcon.Call(icon)
			return
		}
	}
	t.icon = icon
	if t.menuStyle != nil {
		t.menuStyle.icon = icon
	} // native menu loop may receive a state update while visible
	t.iconSize = size
	t.iconState = state
	if prev != 0 {
		trayDestroyIcon.Call(prev)
	}
}
func trFont(d, w int32) uintptr {
	h, _, _ := trCreateFont.Call(uintptr(-trayDip(14, d)), 0, 0, 0, uintptr(w), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(trayUTF16("Segoe UI"))))
	return h
}
func trPanelStyle(d int32, icon uintptr) *trStyle {
	if trHighContrast() {
		return nil
	}
	refreshDashboardPalette()
	s := &trStyle{dpi: d, palette: dashboardTrayPalette(dashSystemLight()), rows: map[uintptr]*trRow{}, icon: icon}
	s.brush, _, _ = dashBrush.Call(s.palette.bg.bgr())
	s.font = trFont(d, 400)
	s.bold = trFont(d, 600)
	if s.brush == 0 || s.font == 0 || s.bold == 0 {
		s.close()
		return nil
	}
	return s
}
func newTrayStyle(h uintptr, d int32, icon uintptr) *trStyle {
	s := trPanelStyle(d, icon)
	if s == nil {
		return nil
	}
	info := trMenuInfo{Mask: 2, Brush: s.brush}
	info.Size = uint32(unsafe.Sizeof(info))
	if ok, _, _ := trSetInfo.Call(h, uintptr(unsafe.Pointer(&info))); ok == 0 {
		s.close()
		return nil
	}
	return s
}
func (s *trStyle) close() {
	for _, v := range []uintptr{s.brush, s.font, s.bold} {
		if v != 0 {
			trDelete.Call(v)
		}
	}
}
func (s *trStyle) newRow(id uintptr, name string, enabled, checked bool) *trRow {
	row := &trRow{id: id, label: name, checked: checked, enabled: enabled}
	row.name, _ = syscall.UTF16FromString(name)
	if len(row.name) == 0 {
		row.name = []uint16{0}
	}
	row.ms = trMSAA{0xaa0df00d, uint32(len(row.name) - 1), &row.name[0]}
	s.rows[id] = row
	return row
}
func (s *trStyle) add(menu uintptr, pos int, id uintptr, name string, enabled, checked bool) bool {
	row := s.newRow(id, name, enabled, checked)
	item := trMii{Mask: 0x100 | 0x40 | 0x20 | 2 | 1, Type: 0x100, ID: uint32(id), Text: &row.name[0], Chars: uint32(len(row.name) - 1), Data: uintptr(unsafe.Pointer(&row.ms))}
	if !enabled {
		item.State |= 3
	}
	if checked {
		item.State |= 8
	}
	item.Size = uint32(unsafe.Sizeof(item))
	ok, _, _ := trInsert.Call(menu, uintptr(pos), 1, uintptr(unsafe.Pointer(&item)))
	return ok != 0
}
func (s *trStyle) measure(ptr uintptr) bool {
	if ptr == 0 {
		return false
	}
	m := (*trMeasure)(unsafe.Pointer(ptr))
	if m.Kind != 1 || s.rows[uintptr(m.ID)] == nil {
		return false
	}
	h := int32(35)
	if uintptr(m.ID) == trHeader {
		h = 41
	} else if uintptr(m.ID) == trDivider {
		h = 9
	}
	m.Width = uint32(trayDip(220, s.dpi))
	m.Height = uint32(trayDip(h, s.dpi))
	return true
}
func (s *trStyle) draw(ptr uintptr) bool {
	if ptr == 0 {
		return false
	}
	return s.drawInfo((*trDrawInfo)(unsafe.Pointer(ptr)))
}
func (s *trStyle) drawInfo(m *trDrawInfo) bool {
	row := s.rows[uintptr(m.ID)]
	if m.Kind != 1 || row == nil {
		return false
	}
	rect := m.Rect
	p := s.palette
	dc := m.DC
	bg := p.bg
	fg := p.text
	ico := p.soft
	selected := m.State&1 != 0 && row.enabled
	if selected {
		bg = p.hover
		ico = p.accent
	}
	if !row.enabled && row.id != trHeader {
		fg = p.disabled
		ico = p.disabled
	}
	fill := func(bounds trRectI, c trayRGB) {
		b, _, _ := dashBrush.Call(c.bgr())
		if b != 0 {
			trFill.Call(dc, uintptr(unsafe.Pointer(&bounds)), b)
			trDelete.Call(b)
		}
	}
	fill(rect, bg)
	if row.id == trDivider {
		yy := (rect.T + rect.B) / 2
		rr := trRectI{rect.L + trayDip(10, s.dpi), yy, rect.R - trayDip(10, s.dpi), yy + 1}
		fill(rr, p.hover)
		return true
	}
	n := trayDip(18, s.dpi)
	xx := rect.L + trayDip(12, s.dpi)
	yy := (rect.T + rect.B - n) / 2
	if row.id == trHeader {
		trIconEx.Call(dc, uintptr(xx), uintptr(yy), s.icon, uintptr(n), uintptr(n), 0, 0, 3)
	} else {
		if row.id == trayActionConnect || row.checked {
			ico = p.accent
		}
		pic := trayGlyph(row.id, int(n), ico, bg, row.checked)
		if len(pic) > 0 {
			b := trBitmap{Size: 40, Width: n, Height: -n, Planes: 1, Bits: 32}
			trData.Call(dc, uintptr(xx), uintptr(yy), uintptr(n), uintptr(n), 0, 0, 0, uintptr(n), uintptr(unsafe.Pointer(&pic[0])), uintptr(unsafe.Pointer(&b)), 0)
			runtime.KeepAlive(pic)
		}
	}
	font := s.font
	if row.id == trHeader {
		font = s.bold
	}
	old, _, _ := trSelect.Call(dc, font)
	defer trSelect.Call(dc, old)
	oldColor, _, _ := trColor.Call(dc, fg.bgr())
	defer trColor.Call(dc, oldColor)
	oldMode, _, _ := trBgMode.Call(dc, 1)
	defer trBgMode.Call(dc, oldMode)
	textrect := rect
	textrect.L += trayDip(42, s.dpi)
	textrect.R -= trayDip(8, s.dpi)
	trDraw.Call(dc, uintptr(unsafe.Pointer(&row.name[0])), uintptr(len(row.name)-1), uintptr(unsafe.Pointer(&textrect)), 0x20|0x4|0x800|0x8000)
	if selected {
		bar := trRectI{rect.L + trayDip(2, s.dpi), rect.T + trayDip(9, s.dpi), rect.L + trayDip(4, s.dpi), rect.B - trayDip(9, s.dpi)}
		fill(bar, p.accent)
	}
	return true
}
