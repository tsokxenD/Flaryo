//go:build windows && amd64

package main

import (
	"os"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	ovUser        = syscall.NewLazyDLL("user32.dll")
	ovGDI         = syscall.NewLazyDLL("gdi32.dll")
	ovKernel      = syscall.NewLazyDLL("kernel32.dll")
	ovFG          = ovUser.NewProc("GetForegroundWindow")
	ovClass       = ovUser.NewProc("GetClassNameW")
	ovPID         = ovUser.NewProc("GetWindowThreadProcessId")
	ovOpen        = ovKernel.NewProc("OpenProcess")
	ovClose       = ovKernel.NewProc("CloseHandle")
	ovExe         = ovKernel.NewProc("QueryFullProcessImageNameW")
	ovShow        = ovUser.NewProc("ShowWindow")
	ovVisible     = ovUser.NewProc("IsWindowVisible")
	ovStyle       = ovUser.NewProc("GetWindowLongW")
	ovSetStyle    = ovUser.NewProc("SetWindowLongW")
	ovAlpha       = ovUser.NewProc("SetLayeredWindowAttributes")
	ovTrack       = ovUser.NewProc("TrackMouseEvent")
	ovOuter       = ovUser.NewProc("GetWindowRect")
	ovClient      = ovUser.NewProc("GetClientRect")
	ovScreen      = ovUser.NewProc("ClientToScreen")
	ovMonitor     = ovUser.NewProc("MonitorFromWindow")
	ovMonitorInfo = ovUser.NewProc("GetMonitorInfoW")
	ovSetPos      = ovUser.NewProc("SetWindowPos")
	ovDPI         = ovUser.NewProc("GetDpiForWindow")
	ovDPIContext  = ovUser.NewProc("SetThreadDpiAwarenessContext")
	ovTimer       = ovUser.NewProc("SetTimer")
	ovInvalidate  = ovUser.NewProc("InvalidateRect")
	ovBegin       = ovUser.NewProc("BeginPaint")
	ovEnd         = ovUser.NewProc("EndPaint")
	ovFill        = ovUser.NewProc("FillRect")
	ovBrush       = ovGDI.NewProc("CreateSolidBrush")
	ovDelete      = ovGDI.NewProc("DeleteObject")
	ovSelect      = ovGDI.NewProc("SelectObject")
	ovStock       = ovGDI.NewProc("GetStockObject")
	ovEllipse     = ovGDI.NewProc("Ellipse")
	ovRoundRect   = ovGDI.NewProc("RoundRect")
	ovRound       = ovGDI.NewProc("CreateRoundRectRgn")
	ovSetRgn      = ovUser.NewProc("SetWindowRgn")
	ovHand        = ovUser.NewProc("LoadCursorW")
	ovSetText     = ovUser.NewProc("SetWindowTextW")
	ovSend        = ovUser.NewProc("SendMessageW")
	ovControls    = syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControlsEx")
	ovTheme       = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")
	ovWndCall     = syscall.NewCallback(ovProc)
	ovActive      *ovState // owned by dedicated message thread; one controller per process
	ovSingle      sync.Mutex
)

type ovRect struct{ Left, Top, Right, Bottom int32 }
type ovMonitorData struct {
	Size         uint32
	Bounds, Work ovRect
	Flags        uint32
}
type ovPaint struct {
	DC                 uintptr
	Erase              int32
	Rect               ovRect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type ovTipInfo struct {
	Size, Flags     uint32
	Owner, ID       uintptr
	Bounds          ovRect
	Module          uintptr
	Text            *uint16
	Param, Reserved uintptr
}
type ovState struct {
	glyphHold                                           ovGlyphHold
	selectionHint                                       bool
	quietUntil                                          time.Time
	token                                               uint64
	tip, module                                         uintptr
	tipAttempted, layerFailed, wakePending, recheckHint bool
	localHooks                                          []uintptr
	hintAt                                              time.Time
	tipInfo                                             ovTipInfo
	tipBuf                                              [384]uint16
	tipText                                             string
	win, target, foreground                             uintptr
	foregroundPID                                       uint32
	geometry                                            ovRect
	geometryExists                                      bool
	geometryUntil, verifyUntil                          time.Time
	geomX, geomY, geomSide                              int32
	timerMS                                             uintptr
	turn                                                uint64
	pending                                             int
	clickPending                                        bool
	pid                                                 uint32
	req                                                 chan ovRequest
	out                                                 chan ovResult
	enabled                                             func() bool
	last, expires                                       time.Time
	host                                                string
	page                                                ovPageKey
	reloadMiss                                          bool
	direct, shown, hover, armed, failed                 bool
	x, y, side                                          int32
}

func ovForegroundChrome() (uintptr, uint32) {
	w, _, _ := ovFG.Call()
	if w == 0 {
		return 0, 0
	}
	p := ovChromePID(w)
	if p == 0 {
		return 0, 0
	}
	return w, p
}

func ovChromePID(w uintptr) uint32 {
	var cls [80]uint16
	n, _, _ := ovClass.Call(w, uintptr(unsafe.Pointer(&cls[0])), uintptr(len(cls)))
	if n == 0 || (!ovChromeClass(syscall.UTF16ToString(cls[:])) && syscall.UTF16ToString(cls[:]) != "MozillaWindowClass") {
		return 0
	}
	var pid uint32
	ovPID.Call(w, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return 0
	}
	h, _, _ := ovOpen.Call(0x1000, 0, uintptr(pid))
	if h == 0 {
		return 0
	}
	defer ovClose.Call(h)
	var buf [1024]uint16
	l := uint32(len(buf))
	ok, _, _ := ovExe.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&l)))
	if ok == 0 || l == 0 || l > uint32(len(buf)) || overlayBrowser(syscall.UTF16ToString(cls[:]), syscall.UTF16ToString(buf[:l]), []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), routeLocalAppData()}) == "" {
		return 0
	}
	return pid
}
func ovCoordinates(w uintptr) (x, y, n int32, ok bool) {
	var r ovRect
	if z, _, _ := ovClient.Call(w, uintptr(unsafe.Pointer(&r))); z == 0 {
		return
	}
	top := trayPoint{X: r.Left, Y: r.Top}
	end := trayPoint{X: r.Right, Y: r.Bottom}
	if a, _, _ := ovScreen.Call(w, uintptr(unsafe.Pointer(&top))); a == 0 {
		return
	}
	if a, _, _ := ovScreen.Call(w, uintptr(unsafe.Pointer(&end))); a == 0 {
		return
	}
	m, _, _ := ovMonitor.Call(w, 2)
	info := ovMonitorData{}
	info.Size = uint32(unsafe.Sizeof(info))
	if m == 0 {
		return
	}
	if a, _, _ := ovMonitorInfo.Call(m, uintptr(unsafe.Pointer(&info))); a == 0 {
		return
	}
	b := info.Bounds
	style, _, _ := ovStyle.Call(w, ^uintptr(15)) // GWL_STYLE (-16)
	covers := top.X <= b.Left && top.Y <= b.Top && end.X >= b.Right && end.Y >= b.Bottom
	if ovFullscreen(covers, uint32(style)) {
		return
	}
	d := uintptr(96)
	if ovDPI.Find() == nil {
		if v, _, _ := ovDPI.Call(w); v >= 72 && v <= 768 {
			d = v
		}
	}
	return ovPlace(top.X, top.Y, end.X, end.Y, info.Work.Left, info.Work.Top, info.Work.Right, info.Work.Bottom, int32(d))
}

// The tooltip is a local non-activating system control, not an element injected into a site.
func (s *ovState) makeTip(mod uintptr) {
	init := [2]uint32{8, 4} // ICC_BAR_CLASSES includes tooltip
	if ok, _, _ := ovControls.Call(uintptr(unsafe.Pointer(&init[0]))); ok == 0 {
		return
	}
	title := trayUTF16("tooltips_class32")
	h, _, _ := trayCreateWindow.Call(0x08000000|0x00000008|0x80, uintptr(unsafe.Pointer(title)), 0, 0x80000000|0x01|0x02, 0, 0, 0, 0, s.win, 0, mod, 0)
	if h == 0 {
		return
	}
	s.tip = h
	if ovTheme.Find() == nil {
		ovTheme.Call(h, uintptr(unsafe.Pointer(trayUTF16("DarkMode_Explorer"))), 0)
	}
	s.tipInfo = ovTipInfo{Flags: 0x01 | 0x10 | 0x100, Owner: s.win, ID: s.win, Text: &s.tipBuf[0]}
	s.tipInfo.Size = uint32(unsafe.Sizeof(s.tipInfo))
	ovSend.Call(h, 0x0432, 0, uintptr(unsafe.Pointer(&s.tipInfo))) // TTM_ADDTOOLW
	ovSend.Call(h, 0x0403, 3, 180)                                 // TTDT_INITIAL
	ovSend.Call(h, 0x0403, 2, 16000)                               // TTDT_AUTOPOP
	ovSend.Call(h, 0x0418, 0, 420)
}
func (s *ovState) label() {
	text := "Адрес недоступен. Домен можно добавить в Flaryo → Маршруты → Сайты."
	if s.host == "" && s.glyphHold.hold {
		text = "Проверяем адрес вкладки…"
	}
	if s.host != "" {
		verb := "Направить напрямую: "
		if s.direct {
			verb = "Вернуть через прокси: "
		}
		if s.failed {
			verb = "Не удалось изменить маршрут: "
		}
		text = verb + s.host
		if s.reloadMiss && !s.failed {
			text += " · маршрут изменён; обнови страницу вручную"
		}
	}
	if text == s.tipText {
		return
	}
	s.tipText = text
	b, e := syscall.UTF16FromString(text)
	if e != nil || len(b) > len(s.tipBuf) {
		return
	}
	copy(s.tipBuf[:], b)
	ovSetText.Call(s.win, uintptr(unsafe.Pointer(&s.tipBuf[0])))
	if s.tip != 0 {
		ovSend.Call(s.tip, 0x0439, 0, uintptr(unsafe.Pointer(&s.tipInfo)))
	}
}

type ovTrackMouse struct {
	Size, Flags uint32
	Window      uintptr
	HoverTime   uint32
}

func (s *ovState) hoverEnter() {
	if s.hover || !s.shown {
		return
	}
	tr := ovTrackMouse{Flags: 2, Window: s.win} // TME_LEAVE, not periodic hover.
	tr.Size = uint32(unsafe.Sizeof(tr))
	if ok, _, _ := ovTrack.Call(uintptr(unsafe.Pointer(&tr))); ok != 0 {
		s.hover = true
		s.last = time.Time{}
		trayPostMessage.Call(s.win, ovWakeMsg, 0, 0)
		ovInvalidate.Call(s.win, 0, 0)
	}
}

func (s *ovState) hide() {
	if v, _, _ := ovVisible.Call(s.win); s.shown || v != 0 {
		if s.tip != 0 {
			ovSend.Call(s.tip, 0x041c, 0, 0)
		} // TTM_POP
		ovShow.Call(s.win, 0)
		s.shown = false
	}
	s.hover = false
	s.armed = false
}
func (s *ovState) pace(ms uintptr) {
	if s.timerMS != ms {
		s.timerMS = ms
		ovTimer.Call(s.win, 1, ms, 0)
	}
}
func (s *ovState) position(now time.Time, w uintptr) (int32, int32, int32, bool) {
	var r ovRect
	if ok, _, _ := ovOuter.Call(w, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return 0, 0, 0, false
	}
	if r != s.geometry || !now.Before(s.geometryUntil) {
		s.geometry = r
		s.geometryUntil = now.Add(350 * time.Millisecond)
		s.geomX, s.geomY, s.geomSide, s.geometryExists = ovCoordinates(w)
	}
	return s.geomX, s.geomY, s.geomSide, s.geometryExists
}

// Immediately remove the authorization to act. A title update alone can be
// entirely cosmetic; keep only the previous rendered stroke during its short re-read.
func (s *ovState) noProof(now time.Time, hard bool) {
	if hard {
		s.glyphHold = ovGlyphHold{}
		s.quietUntil = now.Add(350 * time.Millisecond)
	} else {
		s.glyphHold.miss(now, s.host != "", s.direct)
	}
	s.host = ""
	s.page = ovPageKey{}
	s.token = 0
	s.expires = time.Time{}
	s.direct = false
	s.armed = false
	s.failed = false
}
func (s *ovState) paintGlyph() (bool, bool) {
	return s.glyphHold.glyph(time.Now(), s.host != "", s.direct)
}
func (s *ovState) tick() {
	now := time.Now()
	select {
	case z := <-s.out:
		if s.pending > 0 {
			s.pending--
		}
		if z.click {
			s.clickPending = false
		}
		if z.turn == s.turn && z.window == s.target && s.target != 0 {
			paint := z.direct != s.direct || z.failed != s.failed || (z.host == "") != (s.host == "")
			if s.host != z.host || s.page != z.page {
				s.reloadMiss = false
			}
			if z.click {
				s.reloadMiss = z.reloadMiss
			}
			if z.host == "" {
				// A different parsed URL (including an internal tab) is not a transient failure.
				hard := z.page != (ovPageKey{}) && s.page != (ovPageKey{}) && z.page != s.page
				s.noProof(now, hard)
			} else {
				s.glyphHold = ovGlyphHold{}
				s.quietUntil = time.Time{}
				s.page = z.page
				s.token = z.token
				s.host, s.direct, s.failed = z.host, z.direct, z.failed
				s.expires = now.Add(5 * time.Second)
			}
			s.label()
			if paint {
				ovInvalidate.Call(s.win, 0, 0)
			}
		}
	default:
	}
	if !s.enabled() {
		s.pace(ovIdlePoll)
		s.hide()
		if s.target != 0 || s.foreground != 0 {
			s.turn++
			s.target, s.foreground, s.foregroundPID = 0, 0, 0
			s.setHooks(0)
			s.noProof(now, true)
			select {
			case s.req <- ovRequest{}:
				s.pending++
			default:
			}
		}
		return
	}
	raw, _, _ := ovFG.Call()
	if raw != s.foreground || (raw != 0 && !now.Before(s.verifyUntil)) {
		s.foreground = raw
		s.foregroundPID = 0
		if raw != 0 {
			s.foregroundPID = ovChromePID(raw)
		}
		s.verifyUntil = now.Add(12 * time.Second)
	}
	w, p := raw, s.foregroundPID
	if p == 0 {
		w = 0
	}
	if w != s.target || p != s.pid {
		if s.target != 0 && w == 0 {
			select {
			case s.req <- ovRequest{}:
				s.pending++
			default:
			}
		}
		s.turn++
		s.hide()
		s.noProof(now, true)
		s.target, s.pid = w, p
		s.setHooks(p)
		s.last, s.geometryUntil = time.Time{}, time.Time{}
	}
	if w == 0 {
		s.pace(ovBackgroundPoll)
		return
	}
	s.pace(ovForegroundPoll)
	x, y, n, yes := s.position(now, w)
	if !yes {
		s.hide()
		return
	}
	if s.pending == 0 && now.Sub(s.last) >= ovReadInterval(s.hover, s.host != "") {
		select {
		case s.req <- ovRequest{window: w, pid: p, turn: s.turn, hover: s.hover}:
			s.pending++
			s.last = now
		default:
		}
	}
	if s.host != "" && now.After(s.expires) {
		s.noProof(now, false)
		s.label()
		ovInvalidate.Call(s.win, 0, 0)
	}
	if s.host == "" {
		s.hide()
		return
	}
	if s.glyphHold.hold && !now.Before(s.glyphHold.until) {
		s.glyphHold = ovGlyphHold{}
		s.label()
		ovInvalidate.Call(s.win, 0, 0)
	}
	visible, _, _ := ovVisible.Call(s.win)
	if visible == 0 {
		s.shown = false
	}
	move := !s.shown || x != s.x || y != s.y || n != s.side
	if move {
		placed, _, _ := ovSetPos.Call(s.win, ^uintptr(0), uintptr(x), uintptr(y), uintptr(n), uintptr(n), 0x0010)
		if placed == 0 {
			s.hide()
			return
		}
		if n != s.side || !s.shown {
			if !s.drawLayer(n) {
				s.fallback(n)
			}
		}
		if !s.shown {
			ovShow.Call(s.win, 4) // SW_SHOWNOACTIVATE
			if v, _, _ := ovVisible.Call(s.win); v == 0 {
				return
			}
			if !s.tipAttempted {
				s.tipAttempted = true
				s.makeTip(s.module)
			}
			s.label()
			s.shown = true

			ovInvalidate.Call(s.win, 0, 0)
		}
		s.x, s.y, s.side = x, y, n
	}

}
func (s *ovState) click() {
	if !s.shown || s.clickPending || s.recheckHint || !s.enabled() {
		return
	}
	if fg, _, _ := ovFG.Call(); fg != s.target {
		return
	}
	if s.host == "" || time.Now().After(s.expires) {
		// Fail closed without selecting a route; immediately retry address discovery.
		s.last = time.Time{}
		s.label()
		return
	}
	// A real user may click during the short measurement. Queue behind it, and
	// have the worker compare the currently shown hostname again before applying.
	select {
	case s.req <- ovRequest{window: s.target, pid: s.pid, turn: s.turn, host: s.host, page: s.page, token: s.token, click: true}:
		s.pending++
		s.clickPending = true
		s.last = time.Now()
	default:
	}
}
func ovColor(r, g, b uintptr) uintptr { return r | g<<8 | b<<16 }
func ovPaintShape(dc uintptr, r ovRect, c uintptr, round int32) {
	brush, _, _ := ovBrush.Call(c)
	if brush == 0 {
		return
	}
	old, _, _ := ovSelect.Call(dc, brush)
	if old != 0 {
		if round > 0 {
			ovRoundRect.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), uintptr(round), uintptr(round))
		} else {
			ovEllipse.Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom))
		}
		ovSelect.Call(dc, old)
	}
	ovDelete.Call(brush)
}

func (s *ovState) paint(h uintptr) {
	var p ovPaint
	dc, _, _ := ovBegin.Call(h, uintptr(unsafe.Pointer(&p)))
	if dc == 0 {
		return
	}
	defer ovEnd.Call(h, uintptr(unsafe.Pointer(&p)))
	if !s.layerFailed && s.side > 0 {
		if s.drawLayer(s.side) {
			return
		}
		s.fallback(s.side)
	}
	var r ovRect
	ovClient.Call(h, uintptr(unsafe.Pointer(&r)))
	n := min(r.Right, r.Bottom)
	if n < 10 {
		return
	}
	// Geometry matches the authored SVG at 36 DIP and scales for the monitor.
	scale := func(v int32) int32 { return (v*n + 18) / 36 }
	pen, _, _ := ovStock.Call(8) // NULL_PEN; all shapes are fill-only.
	prev, _, _ := ovSelect.Call(dc, pen)
	if prev != 0 {
		defer ovSelect.Call(dc, prev)
	}
	bg, rim, fg := ovColor(36, 33, 31), ovColor(128, 96, 76), ovColor(255, 193, 153)
	known, showDirect := s.paintGlyph()
	if showDirect {
		bg, rim, fg = ovColor(32, 39, 36), ovColor(85, 118, 104), ovColor(173, 241, 210)
	}
	if s.hover {
		bg, rim = ovColor(58, 47, 41), ovColor(193, 136, 101)
		if showDirect {
			bg, rim = ovColor(43, 64, 55), ovColor(123, 182, 155)
		}
	}
	if s.armed {
		bg = ovColor(80, 60, 48)
	}
	if s.failed {
		fg = ovColor(255, 157, 147)
	}
	if !known {
		fg = ovColor(195, 182, 173)
	}
	// Cover the full clipped native region, then draw the inner body.
	clear, _, _ := ovBrush.Call(rim)
	if clear != 0 {
		ovFill.Call(dc, uintptr(unsafe.Pointer(&r)), clear)
		ovDelete.Call(clear)
	}
	i := max(1, scale(1))
	ovPaintShape(dc, ovRect{i, i, n - i, n - i}, bg, 0)
	m := n / 2
	a, b := scale(12), scale(24)
	w := max(2, scale(2))
	lo, hi := m-w/2, m+(w+1)/2
	if !known {
		for _, centre := range []int32{m - scale(4), m, m + scale(4)} {
			ovPaintShape(dc, ovRect{centre - w/2, lo, centre + (w+1)/2, hi}, fg, w)
		}
		return
	}
	ovPaintShape(dc, ovRect{a, lo, b, hi}, fg, w)
	if !showDirect {
		ovPaintShape(dc, ovRect{lo, a, hi, b}, fg, w)
	}
}
func ovProc(h uintptr, m uint32, w, l uintptr) uintptr {
	s := ovActive
	if s != nil && s.win == h {
		switch m {
		case 0x0021:
			return 3 // MA_NOACTIVATE
		case 0x0014:
			return 1
		case 0x000f:
			s.paint(h)
			return 0
		case ovWakeMsg:
			s.hintedTick()
			return 0
		case ovWorkerMsg:
			s.tick()
			return 0
		case 0x02e0:
			s.geometryUntil = time.Time{}
			trayPostMessage.Call(h, ovWakeMsg, 0, 0)
			return 0
		case 0x0113:
			s.tick()
			return 0
		case 0x0200: // WM_MOUSEMOVE
			s.hoverEnter()
			return 0
		case 0x02a3: // WM_MOUSELEAVE
			s.hover, s.armed = false, false
			ovInvalidate.Call(h, 0, 0)
			return 0
		case 0x0201:
			s.armed = s.host != "" && !s.recheckHint && !time.Now().After(s.expires)
			ovInvalidate.Call(h, 0, 0)
			return 0
		case 0x0202:
			if s.armed {
				s.armed = false
				s.click()
				ovInvalidate.Call(h, 0, 0)
			}
			return 0
		case 0x0010:
			trayDestroyWindow.Call(h)
			return 0
		case 0x0002:
			trayPostQuit.Call(0)
			return 0
		}
	}
	a, _, _ := trayDefWindowProc.Call(h, uintptr(m), w, l)
	return a
}

func startChromeOverlay(enabled func() bool, isDirect func(string) bool, toggle func(string) (bool, error)) func() {
	if enabled == nil || isDirect == nil || toggle == nil || !ovSingle.TryLock() {
		return func() {}
	}
	halt := make(chan struct{})
	go func() {
		defer ovSingle.Unlock()
		// No overlay HWND, common controls, or COM apartment during cold app start.
		wake := time.NewTicker(time.Duration(ovIdlePoll) * time.Millisecond)
		for !enabled() {
			select {
			case <-halt:
				wake.Stop()
				return
			case <-wake.C:
			}
		}
		wake.Stop()
		select {
		case <-halt:
			return
		default:
		}
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if ovDPIContext.Find() == nil {
			prior, _, _ := ovDPIContext.Call(^uintptr(3))
			if prior != 0 {
				defer ovDPIContext.Call(prior)
			}
		}
		mod, _, _ := trayGetModule.Call(0)
		name := trayUTF16("EmberlaneChromeRouteControl")
		cursor, _, _ := ovHand.Call(0, 32649)
		cl := trayWndClass{Proc: ovWndCall, Module: mod, Cursor: cursor, ClassName: name}
		cl.Size = uint32(unsafe.Sizeof(cl))
		if v, _, _ := trayRegisterClass.Call(uintptr(unsafe.Pointer(&cl))); v == 0 {
			return
		}
		defer trayUnregisterClass.Call(uintptr(unsafe.Pointer(name)), mod)
		h, _, _ := trayCreateWindow.Call(0x80000|0x08000000|0x00000008|0x00000080, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(trayUTF16("Flaryo · маршрут сайта"))), 0x80000000, 0, 0, 28, 28, 0, 0, mod, 0)
		if h == 0 {
			return
		}
		s := &ovState{win: h, module: mod, req: make(chan ovRequest, 2), out: make(chan ovResult, 2), enabled: enabled}
		ovActive = s
		defer func() { ovActive = nil }()
		globalHook := ovInstall(3, 0)
		defer func() {
			s.clearHooks()
			if globalHook != 0 {
				ovUnhook.Call(globalHook)
			}
		}()
		go ovWork(s.req, s.out, halt, enabled, isDirect, toggle, h)
		closed := make(chan struct{})
		defer close(closed)
		go func() {
			select {
			case <-halt:
				trayPostMessage.Call(h, 0x0010, 0, 0)
			case <-closed:
			}
		}()
		s.tick()
		var m trayMessage
		for {
			n, _, _ := trayGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(n) <= 0 {
				return
			}
			trayTranslate.Call(uintptr(unsafe.Pointer(&m)))
			trayDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	var once sync.Once
	return func() { once.Do(func() { close(halt) }) }
}
