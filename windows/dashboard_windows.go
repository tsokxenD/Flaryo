//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	webview "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

type nativeDashboard struct {
	mu                 sync.Mutex
	view               webview.WebView
	starting, finished bool
	wantShown          bool
	compact            bool
	worker             bool
}

var showDash = syscall.NewLazyDLL("user32.dll").NewProc("ShowWindow")
var foregroundDash = syscall.NewLazyDLL("user32.dll").NewProc("SetForegroundWindow")
var userDash = syscall.NewLazyDLL("user32.dll")
var loadDashIcon = userDash.NewProc("LoadImageW")
var dashSend = userDash.NewProc("SendMessageW")
var dashDestroyedIcon = userDash.NewProc("DestroyIcon")

var dashDWM = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
var dashParameters = userDash.NewProc("SystemParametersInfoW")
var dashPost = userDash.NewProc("PostMessageW")
var dashDestroy = userDash.NewProc("DestroyWindow")
var dashIconic = userDash.NewProc("IsIconic")
var dashMonitor = userDash.NewProc("MonitorFromWindow")
var dashMonitorInfo = userDash.NewProc("GetMonitorInfoW")

var dashGDI = windows.NewLazySystemDLL("gdi32.dll")
var dashKernel = windows.NewLazySystemDLL("kernel32.dll")
var dashBrush = dashGDI.NewProc("CreateSolidBrush")
var dashGetClassName = userDash.NewProc("GetClassNameW")
var dashGetParent = userDash.NewProc("GetParent")
var dashStyle = userDash.NewProc("GetWindowLongW")
var dashSetStyle = userDash.NewProc("SetWindowLongW")
var dashSetPos = userDash.NewProc("SetWindowPos")
var dashSetClass = userDash.NewProc("SetClassLongPtrW")
var dashSetClass32 = userDash.NewProc("SetClassLongW")
var dashSetHook = userDash.NewProc("SetWindowsHookExW")
var dashCallNext = userDash.NewProc("CallNextHookEx")
var dashUnhook = userDash.NewProc("UnhookWindowsHookEx")
var dashThreadID = dashKernel.NewProc("GetCurrentThreadId")

const (
	dashLaunchARGB      = "FF151617"
	dashLaunchCOLORREF  = 0x00171615
	dashStyleIndex      = ^uintptr(15) // GWL_STYLE = -16
	dashBackgroundIndex = ^uintptr(9)  // GCLP_HBRBACKGROUND = -10
	dashResizeStyle     = 0x00050000   // WS_THICKFRAME | WS_MAXIMIZEBOX
)

var dashLaunchOnce sync.Once
var dashLaunchBrush, dashLightBrush, dashLaunchCallback uintptr
var themeBrushes sync.Map
var dashInitialWindows sync.Map // keyed by this process's owner GUI thread ID

type dashCreatedMessage struct {
	Result, LParam, WParam uintptr
	Message                uint32
	Window                 uintptr
}

type dashStartupFrame struct {
	window    uintptr
	dashboard *nativeDashboard
}

func setFixedDashboardFrame(h uintptr) {
	style, _, _ := dashStyle.Call(h, dashStyleIndex)
	if style&dashResizeStyle != 0 {
		dashSetStyle.Call(h, dashStyleIndex, style&^dashResizeStyle)
		dashSetPos.Call(h, 0, 0, 0, 0, 0, 0x0037) // hide resize affordances without resizing the window
	}
}

func paintDashboardBeforeShow(h uintptr) {
	brush := dashLaunchBrush
	if dashBright.Load() {
		brush = dashLightBrush
	}
	if palette, ok := chosenPalette(); ok {
		c := palette.bg.bgr()
		if old, found := themeBrushes.Load(c); found {
			brush = old.(uintptr)
		} else if b, _, _ := dashBrush.Call(c); b != 0 {
			themeBrushes.Store(c, b)
			brush = b
		}
	}
	if brush != 0 {
		// The class brush is kept alive for the life of the application.
		if e := dashSetClass.Find(); e == nil {
			dashSetClass.Call(h, dashBackgroundIndex, brush)
		} else if e := dashSetClass32.Find(); e == nil {
			dashSetClass32.Call(h, dashBackgroundIndex, brush)
		}
	}
	setFixedDashboardFrame(h)
	colorDashboardTitle(h)
}

func dashboardCreateHook(code int, wp, lp uintptr) uintptr {
	if code == 0 && lp != 0 {
		m := (*dashCreatedMessage)(unsafe.Pointer(lp))
		if m.Message == 1 && m.Window != 0 && m.Result == 0 { // WM_CREATE succeeded, before ShowWindow.
			thread, _, _ := dashThreadID.Call()
			if v, found := dashInitialWindows.Load(thread); found {
				s := v.(*dashStartupFrame)
				if s.window == 0 {
					var class [32]uint16
					n, _, _ := dashGetClassName.Call(m.Window, uintptr(unsafe.Pointer(&class[0])), uintptr(len(class)))
					parent, _, _ := dashGetParent.Call(m.Window)
					// This is the exact private host class from the pinned go-webview2 wrapper.
					if n == 7 && windows.UTF16ToString(class[:]) == "webview" && parent == 0 {
						s.window = m.Window
						paintDashboardBeforeShow(m.Window)
						if s.dashboard != nil {
							installDashboardHook(m.Window, s.dashboard, nil)
							s.dashboard.mu.Lock()
							compact := s.dashboard.compact
							s.dashboard.mu.Unlock()
							dashboardPlace(m.Window, dashBoundsForWindow(m.Window, compact, 0))
						}
					}
				}
			}
		}
	}
	r, _, _ := dashCallNext.Call(0, uintptr(code), wp, lp)
	return r
}

func prepareDashboardStartup(d *nativeDashboard) (*dashStartupFrame, func()) {
	// WebView2 reads this before controller creation. Applying the color after
	// construction leaves the renderer's default white frame visible on cold start.
	argb := dashLaunchARGB
	if dashBright.Load() {
		argb = "FFF9F9F9"
	}
	if p, ok := chosenPalette(); ok {
		argb = fmt.Sprintf("FF%02X%02X%02X", p.bg.R, p.bg.G, p.bg.B)
	}
	_ = os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", argb)
	s := &dashStartupFrame{dashboard: d}
	if dashSetHook.Find() != nil || dashCallNext.Find() != nil || dashUnhook.Find() != nil {
		return s, func() {}
	}
	dashLaunchOnce.Do(func() {
		dashLaunchBrush, _, _ = dashBrush.Call(dashLaunchCOLORREF)
		dashLightBrush, _, _ = dashBrush.Call(0x00f9f9f9)
		dashLaunchCallback = syscall.NewCallback(dashboardCreateHook)
	})
	thread, _, _ := dashThreadID.Call()
	dashInitialWindows.Store(thread, s)
	hook, _, _ := dashSetHook.Call(12, dashLaunchCallback, 0, thread) // WH_CALLWNDPROCRET; own thread only.
	return s, func() {
		if hook != 0 {
			dashUnhook.Call(hook)
		}
		dashInitialWindows.Delete(thread)
	}
}

type dashNativeRect struct{ Left, Top, Right, Bottom int32 }
type dashNativeMonitorInfo struct {
	Size          uint32
	Monitor, Work dashNativeRect
	Flags         uint32
}

// One launch-time size; fit the current monitor's work area on small screens.
func fixedDashboardSize(hwnd uintptr) (int, int) {
	w, h := 1140, 720
	mon, _, _ := dashMonitor.Call(hwnd, 2)
	if mon != 0 {
		var m dashNativeMonitorInfo
		m.Size = uint32(unsafe.Sizeof(m))
		if ok, _, _ := dashMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&m))); ok != 0 {
			if sw := int(m.Work.Right-m.Work.Left) - 26; sw > 220 && sw < w {
				w = sw
			}
			if sh := int(m.Work.Bottom-m.Work.Top) - 52; sh > 220 && sh < h {
				h = sh
			}
		}
	}
	return w, h
}

var dashControls = windows.NewLazySystemDLL("comctl32.dll")
var dashSetSubclass = dashControls.NewProc("SetWindowSubclass")
var dashRemoveSubclass = dashControls.NewProc("RemoveWindowSubclass")
var dashNextSubclass = dashControls.NewProc("DefSubclassProc")
var dashSubclassCallback uintptr
var dashSubclassOnce sync.Once
var dashHooks sync.Map // HWND → *dashboardHook; mutable hook state belongs to its window thread.

const (
	dashSubclassID      = 1
	dashWMClose         = 0x0010
	dashWMSystemCommand = 0x0112
	dashWMNCDestroy     = 0x0082
	dashWMMoving        = 0x0216
	dashWMEnterSizeMove = 0x0231
	dashWMExitSizeMove  = 0x0232
)

type dashboardHook struct {
	d            *nativeDashboard
	eval         func(string)
	moving       bool
	frame        dashShapeAnim
	pendingShape bool
}

func (s *dashboardHook) setMoving(moving bool) {
	if s.moving == moving {
		return
	}
	s.moving = moving
	if s.eval == nil {
		return
	} // Startup can receive a close before the controller exists.
	if moving {
		s.eval("window.emberlaneSetMoving?.(true)")
	} else {
		s.eval("window.emberlaneSetMoving?.(false)")
	}
}
func dashSubclassProc(h, msg, wparam, lparam, id, _ uintptr) uintptr {
	if value, ok := dashHooks.Load(h); ok {
		s := value.(*dashboardHook)
		switch msg {
		case 0x001a, 0x031a:
			refreshDashboardPalette()
			colorDashboardTitle(h)
		case 0x0084: // WM_NCHITTEST: no user resizing even if a composition theme exposes a frame edge.
			r, _, _ := dashNextSubclass.Call(h, msg, wparam, lparam)
			if r >= 10 && r <= 17 {
				return 18
			}
			return r
		case 0x00a3:
			if wparam == 2 {
				return 0
			} // no double-click maximize on title bar; moving remains allowed
		case 0x0113:
			if wparam == dashAnimationTimer {
				s.tickFrame(h)
				return 0
			}
		case 0x02e0: // browser/OS keep their required DPI notifications; refit internally on the new monitor
			wasAnimating := s.frame.active
			s.stopFrame(h)
			r, _, _ := dashNextSubclass.Call(h, msg, wparam, lparam)
			s.d.mu.Lock()
			c := s.d.compact
			s.d.mu.Unlock()
			if v, _, _ := dashIconic.Call(h); v != 0 {
				s.pendingShape = true
			} else {
				dashboardPlace(h, dashBoundsForWindow(h, c, int(wparam&0xffff)))
				if wasAnimating {
					s.noteSettled()
				}
			}
			return r
		case 5:
			if s.pendingShape && wparam != 1 {
				s.pendingShape = false
				s.d.mu.Lock()
				c := s.d.compact
				s.d.mu.Unlock()
				dashboardPlace(h, dashBoundsForWindow(h, c, 0))
			}
		case dashWMSystemCommand:
			switch wparam & 0xfff0 {
			case 0xf000, 0xf030: // SC_SIZE / SC_MAXIMIZE. Moving and minimizing still work.
				return 0
			}
		case dashWMEnterSizeMove:
			s.finishFrame(h)
			s.setMoving(true)
		case dashWMExitSizeMove:
			s.setMoving(false)
		case dashWMMoving:
			// The pinned go-webview2 wrapper notifies the same controller on
			// WM_MOVING (before movement) and WM_MOVE (the actual new position).
			// Keep every real WM_MOVE/WM_SIZE; skip only the redundant pre-move
			// COM call during the native drag loop.
			if s.moving {
				return 0
			}
		case dashWMClose:
			s.finishFrame(h)
			s.d.mu.Lock()
			quitting := s.d.finished
			if !quitting {
				s.d.wantShown = false
			}
			s.d.mu.Unlock()
			if !quitting {
				// HWND visibility does not reliably update WebView2's document.hidden.
				s.setMoving(true)
				showDash.Call(h, 0) // X hides, then the isolated UI process can release the entire WebView2 tree.
				if s.d.worker {
					// Destroy the actual owner window on its GUI thread, let
					// the native WebView run loop unwind, and then end only
					// this disposable dashboard process.
					if s.eval != nil {
						s.d.mu.Lock()
						s.d.finished = true
						s.d.mu.Unlock()
						dashDestroy.Call(h)
					} else {
						go func() { os.Exit(0) }()
					}
				}
				return 0
			}
		case dashWMNCDestroy:
			s.stopFrame(h)
			dashRemoveSubclass.Call(h, dashSubclassCallback, id)
			dashHooks.Delete(h)
		}
	}
	r, _, _ := dashNextSubclass.Call(h, msg, wparam, lparam)
	return r
}
func installDashboardHook(h uintptr, d *nativeDashboard, eval func(string)) {
	if prev, ok := dashHooks.Load(h); ok {
		prev.(*dashboardHook).eval = eval
		return
	}
	// Failure leaves normal Win32 behavior intact (including WM_CLOSE).
	if h == 0 || dashSetSubclass.Find() != nil || dashRemoveSubclass.Find() != nil || dashNextSubclass.Find() != nil {
		return
	}
	dashSubclassOnce.Do(func() { dashSubclassCallback = syscall.NewCallback(dashSubclassProc) })
	dashHooks.Store(h, &dashboardHook{d: d, eval: eval})
	if ok, _, _ := dashSetSubclass.Call(h, dashSubclassCallback, dashSubclassID, 0); ok == 0 {
		dashHooks.Delete(h)
	}
}

func colorDashboardTitle(h uintptr) {
	if h == 0 || dashDWM.Find() != nil {
		return
	}
	// Do not override Windows' high-contrast palette.
	var contrast struct {
		Size, Flags uint32
		Scheme      *uint16
	}
	contrast.Size = uint32(unsafe.Sizeof(contrast))
	ok, _, _ := dashParameters.Call(0x42, uintptr(contrast.Size), uintptr(unsafe.Pointer(&contrast)), 0)
	if ok != 0 && contrast.Flags&1 != 0 {
		return
	}
	set := func(id uintptr, v uint32) uintptr {
		rc, _, _ := dashDWM.Call(h, id, uintptr(unsafe.Pointer(&v)), 4)
		return rc
	}
	dark := uint32(1)
	if dashBright.Load() {
		dark = 0
	}
	if set(20, dark) != 0 {
		set(19, dark)
	} // older Windows 10 builds
	// DWM colors (COLORREF BGR). Explicit colors work even when Windows is light (Windows 11).
	if p, ok := chosenPalette(); ok {
		set(35, uint32(p.bg.bgr()))
		set(36, uint32(p.text.bgr()))
		set(34, uint32(p.hover.bgr()))
		return
	}
	if dark == 0 {
		set(35, 0x00f9f9f9)
		set(36, 0x002c2b29)
		set(34, 0x00deddda)
		return
	}
	set(35, 0x00181716)
	set(36, 0x00eeefef)
	set(34, 0x002f2d2b)
}

func (d *nativeDashboard) open(address, data string) {
	d.mu.Lock()
	if d.finished {
		d.mu.Unlock()
		return
	}
	d.wantShown = true
	if v := d.view; v != nil {
		d.mu.Unlock()
		v.Dispatch(func() {
			d.mu.Lock()
			current := d.view == v && !d.finished
			d.mu.Unlock()
			if !current {
				return
			}
			h := uintptr(v.Window())
			if minimized, _, _ := dashIconic.Call(h); minimized != 0 {
				showDash.Call(h, 9) // restore minimized window
			} else {
				showDash.Call(h, 5) // preserve the current normal/maximized placement
			}
			if value, ok := dashHooks.Load(h); ok {
				value.(*dashboardHook).setMoving(false)
			}
			foregroundDash.Call(h)
		})
		return
	}
	if d.starting {
		d.mu.Unlock()
		return
	}
	d.starting = true
	d.mu.Unlock()
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if trDpiContext.Find() == nil {
			old, _, _ := trDpiContext.Call(^uintptr(3))
			if old != 0 {
				defer trDpiContext.Call(old)
			}
		}
		d.mu.Lock()
		compact := d.compact
		d.mu.Unlock()
		bounds := dashBoundsForWindow(0, compact, 0)
		initialW, initialH := bounds.W, bounds.H
		shell, releaseStartup := prepareDashboardStartup(d)
		v := webview.NewWithOptions(webview.WebViewOptions{Debug: false, DataPath: filepath.Join(data, "Dashboard"), AutoFocus: false, WindowOptions: webview.WindowOptions{Title: "Flaryo", Width: uint(initialW), Height: uint(initialH), Center: true, IconId: 1}})
		releaseStartup()
		d.mu.Lock()
		d.starting = false
		if v == nil {
			d.mu.Unlock()
			if shell.window != 0 {
				dashDestroy.Call(shell.window)
			}
			alert("Не удалось открыть интерфейс Flaryo. Установи Microsoft Edge WebView2 Runtime и запусти программу снова.")
			return
		}
		if d.finished {
			d.mu.Unlock()
			dashDestroy.Call(uintptr(v.Window()))
			return
		}
		d.view = v
		wantShown := d.wantShown
		d.mu.Unlock()
		h := uintptr(v.Window())
		installDashboardHook(h, d, v.Eval)
		if value, ok := dashHooks.Load(h); ok {
			hook := value.(*dashboardHook)
			if !wantShown {
				hook.moving = true
				v.Init("window.__emberlaneNativePaused = true")
				showDash.Call(h, 0)
			} else if hook.moving {
				hook.moving = false
				showDash.Call(h, 5)
			}
		}
		mod, _, _ := trayGetModule.Call(0)
		for i, size := range []uintptr{16, 32} {
			icon, _, _ := loadDashIcon.Call(mod, 1, 1, size, size, 0)
			if icon != 0 {
				dashSend.Call(h, 0x80, uintptr(i), icon)
				defer dashDestroyedIcon.Call(icon)
			}
		}
		if shell.window == 0 {
			paintDashboardBeforeShow(uintptr(v.Window()))
		}
		// The HWND is fixed before its first paint; do not resize or reflow again
		// when the controller finishes initialization.
		if compact {
			address += "?setup=1"
		}
		v.Init("window.__emberlaneShapeEvents=true")
		v.Navigate(address)
		v.Run()
		d.mu.Lock()
		d.view = nil
		d.mu.Unlock()
		if d.worker {
			os.Exit(0)
		}
	}()
}
func (d *nativeDashboard) close() {
	d.mu.Lock()
	d.finished = true
	v := d.view
	d.mu.Unlock()
	if v != nil {
		// Post to the owner HWND, not the calling thread's WM_QUIT queue.
		dashPost.Call(uintptr(v.Window()), dashWMClose, 0, 0)
	}
}
func atomicSettingsReplace(src, dst string) error {
	a, e := syscall.UTF16PtrFromString(src)
	if e != nil {
		return e
	}
	b, e := syscall.UTF16PtrFromString(dst)
	if e != nil {
		return e
	}
	p := syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")
	r, _, e := p.Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b)), 0x1|0x8)
	if r == 0 {
		return e
	}
	return nil
}
