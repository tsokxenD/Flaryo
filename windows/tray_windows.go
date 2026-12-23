//go:build windows

package main

import (
	_ "embed"
	"errors"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

//go:embed assets/emberlane-icon.bin
var trayIcon []byte

const (
	trayWMNotify      = 0x8000 + 73
	trayWMVisual      = 0x8000 + 75
	trayWMImport      = 0x8000 + 74
	trayWMClose       = 0x0010
	trayWMDestroy     = 0x0002
	trayWMContextMenu = 0x007b
	trayWMLButtonUp   = 0x0202
	trayWMRButtonUp   = 0x0205
	trayNINSelect     = 0x0400
	trayNINKeySelect  = 0x0401
)

var (
	trayUser            = syscall.NewLazyDLL("user32.dll")
	trayShell           = syscall.NewLazyDLL("shell32.dll")
	trayKernel          = syscall.NewLazyDLL("kernel32.dll")
	trayGetModule       = trayKernel.NewProc("GetModuleHandleW")
	trayRegisterClass   = trayUser.NewProc("RegisterClassExW")
	trayUnregisterClass = trayUser.NewProc("UnregisterClassW")
	trayCreateWindow    = trayUser.NewProc("CreateWindowExW")
	trayDefWindowProc   = trayUser.NewProc("DefWindowProcW")
	trayDestroyWindow   = trayUser.NewProc("DestroyWindow")
	trayGetMessage      = trayUser.NewProc("GetMessageW")
	trayTranslate       = trayUser.NewProc("TranslateMessage")
	trayDispatch        = trayUser.NewProc("DispatchMessageW")
	trayPostQuit        = trayUser.NewProc("PostQuitMessage")
	trayPostMessage     = trayUser.NewProc("PostMessageW")
	trayRegisterEvent   = trayUser.NewProc("RegisterWindowMessageW")
	trayCreateIcon      = trayUser.NewProc("CreateIconFromResourceEx")
	trayDestroyIcon     = trayUser.NewProc("DestroyIcon")
	trayNotify          = trayShell.NewProc("Shell_NotifyIconW")
	trayCreatePopup     = trayUser.NewProc("CreatePopupMenu")
	trayAppendMenu      = trayUser.NewProc("AppendMenuW")
	trayTrackPopup      = trayUser.NewProc("TrackPopupMenu")
	trayDestroyMenu     = trayUser.NewProc("DestroyMenu")
	trayForeground      = trayUser.NewProc("SetForegroundWindow")
	trayCursor          = trayUser.NewProc("GetCursorPos")
	trayWndCallback     = syscall.NewCallback(trayWndProc)
	traySingleton       sync.Mutex
	trayInUse           bool
	trayHandle          uintptr
	trayDone            chan struct{}
	// This state is read/written only by the locked Win32 message thread.
	trayActive *trayState
)

type trayWndClass struct {
	Size, Style                      uint32
	Proc                             uintptr
	ClassExtra, WindowExtra          int32
	Module, Icon, Cursor, Background uintptr
	MenuName, ClassName              *uint16
	SmallIcon                        uintptr
}
type trayPoint struct{ X, Y int32 }
type trayMessage struct {
	Window         uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Point          trayPoint
	Private        uint32
}
type trayNotifyData struct {
	Size                uint32
	Window              uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	Title               [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}
type trayState struct {
	menuStyle                    *trStyle
	iconState                    uint32
	iconSize                     int
	menuOpen                     bool
	popup                        *trPanel
	togglePending, wasConnected  bool
	window, icon, taskbarCreated uintptr
	shown, v4                    bool
	actions                      trayActions
	quitting                     sync.Once
}

func trayUTF16(value string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(value)
	return p
}

func (t *trayState) notify(kind uintptr, data *trayNotifyData) bool {
	result, _, _ := trayNotify.Call(kind, uintptr(unsafe.Pointer(data)))
	return result != 0
}
func (t *trayState) data() trayNotifyData {
	d := trayNotifyData{Size: uint32(unsafe.Sizeof(trayNotifyData{})), Window: t.window, ID: 1}
	return d
}
func (t *trayState) add() bool {
	d := t.data()
	d.Flags, d.Callback, d.Icon = 0x01|0x02|0x04|0x80, trayWMNotify, t.icon
	tip, _ := syscall.UTF16FromString(trayVisualTip(t.iconState))
	copy(d.Tip[:], tip)
	t.shown = t.notify(0, &d) // NIM_ADD
	if t.shown {
		d = t.data()
		d.Version = 4
		t.v4 = t.notify(4, &d) // NIM_SETVERSION
	}
	return t.shown
}
func (t *trayState) remove() {
	if t.shown {
		d := t.data()
		t.notify(2, &d) // NIM_DELETE
		t.shown = false
	}
}
func (t *trayState) menu(wp uintptr, v4 bool) {
	if t.menuOpen || t.popup != nil {
		return
	}
	t.menuOpen = true
	defer func() { t.menuOpen = false }()
	point, dpi, flags := trAnchor(t, wp, v4)
	t.refreshIcon(dpi)
	startup, err := startupEnabled()
	connected := t.actions.Connected != nil && t.actions.Connected()
	if t.openPanel(point, dpi, flags, startup, err == nil, connected) {
		return // modeless: same HWND remains alive on both toggle actions.
	}
	h, style := t.buildTrayMenu(dpi, connected, startup, err == nil, true)
	if h == 0 {
		return
	}
	defer func() {
		trayDestroyMenu.Call(h)
		t.menuStyle = nil
		if style != nil {
			style.close()
		}
	}()
	trayForeground.Call(t.window)
	choice, _, _ := trayTrackPopup.Call(h, flags, uintptr(point.X), uintptr(point.Y), 0, t.window, 0)
	trayPostMessage.Call(t.window, 0, 0, 0)
	if t.shown {
		d := t.data()
		t.notify(3, &d)
	} // return keyboard focus to notification area
	call := func(f func()) func() {
		if f == nil {
			return nil
		}
		return func() { go f() }
	}
	if failure := trayPerform(choice, startup, err == nil, call(t.actions.Show), call(t.actions.Toggle), t.requestQuit, setStartup); failure != nil && t.actions.Report != nil {
		go t.actions.Report(failure)
	}
}

// If an owner-drawn row cannot be inserted, discard the entire partial menu
// and try once with plain Windows strings. Never show a partially actionable menu.
func (t *trayState) buildTrayMenu(dpi int32, connected, startup, available, custom bool) (uintptr, *trStyle) {
	h, _, _ := trayCreatePopup.Call()
	if h == 0 {
		return 0, nil
	}
	var style *trStyle
	if custom {
		style = newTrayStyle(h, dpi, t.icon)
	}
	t.menuStyle = style
	add := func(pos int, id uintptr, name string, enabled, checked bool) bool {
		if style != nil {
			return style.add(h, pos, id, name, enabled, checked)
		}
		var f uintptr
		if id == trDivider {
			f = 0x800
		} else if !enabled {
			f = 1
		}
		if checked {
			f |= 8
		}
		ok, _, _ := trayAppendMenu.Call(h, f, id, uintptr(unsafe.Pointer(trayUTF16(name))))
		return ok != 0
	}
	ok := add(0, trHeader, "Flaryo", false, false)
	pos := 1
	for _, item := range trayItems(connected, startup, available) {
		if !ok {
			break
		}
		if item.id == trayActionQuit {
			ok = add(pos, trDivider, "", false, false)
			pos++
		}
		if ok {
			ok = add(pos, item.id, item.label, item.enabled && (item.id != trayActionConnect || t.actions.Toggle != nil), item.checked)
			pos++
		}
	}
	if ok {
		return h, style
	}
	trayDestroyMenu.Call(h)
	t.menuStyle = nil
	if style != nil {
		style.close()
		return t.buildTrayMenu(dpi, connected, startup, available, false)
	}
	return 0, nil
}
func (t *trayState) requestQuit() {
	t.quitting.Do(func() {
		t.remove()
		go t.actions.Quit()
		trayPostMessage.Call(t.window, trayWMClose, 0, 0)
	})
}
func trayWndProc(h uintptr, message uint32, w, l uintptr) uintptr {
	t := trayActive
	if t != nil && t.popup != nil && t.popup.h == h {
		if result, handled := t.popup.message(t, message, w, l); handled {
			return result
		}
	}
	if t == nil || t.window != h {
		r, _, _ := trayDefWindowProc.Call(h, uintptr(message), w, l)
		return r
	}
	if t.taskbarCreated != 0 && uintptr(message) == t.taskbarCreated {
		// Explorer restart discards existing registration, not our process/window.
		t.shown = false
		t.add()
		return 0
	}
	switch message {
	case 0x002c:
		if t.menuStyle != nil && t.menuStyle.measure(l) {
			return 1
		}
	case 0x002b:
		if t.menuStyle != nil && t.menuStyle.draw(l) {
			return 1
		}
	case trToggleDone:
		t.togglePending = false
		if t.popup != nil {
			t.popup.syncConnection(t)
		}
		return 0
	case trayWMVisual, 0x001a, 0x02e0:
		_, dpi, _ := trAnchor(t, 0, false)
		t.refreshIcon(dpi)
		if t.popup != nil {
			t.popup.syncConnection(t)
		}
	case trayWMImport:
		t.actions.Show()
		return 0
	case trayWMNotify:
		event := uint32(l)
		if t.v4 {
			event &= 0xffff
		}
		switch event {
		case trayNINSelect, trayNINKeySelect:
			go t.actions.Show()
		case trayWMLButtonUp:
			if !t.v4 {
				go t.actions.Show()
			}
		case trayWMContextMenu:
			if t.v4 {
				t.menu(w, true)
			}
		case trayWMRButtonUp:
			if !t.v4 {
				t.menu(0, false)
			}
		}
		return 0
	case trayWMClose:
		if t.popup != nil {
			t.popup.close(t, false)
		}
		t.remove()
		trayDestroyWindow.Call(h)
		return 0
	case trayWMDestroy:
		t.remove()
		trayPostQuit.Call(0)
		return 0
	}
	r, _, _ := trayDefWindowProc.Call(h, uintptr(message), w, l)
	return r
}

// startTray registers a shell icon for the whole lifetime of the process, regardless of dashboard visibility.
func startTray(actions trayActions) error {
	if actions.Show == nil || actions.Quit == nil {
		return errors.New("Нет обработчиков меню Flaryo")
	}
	traySingleton.Lock()
	if trayInUse {
		traySingleton.Unlock()
		return errors.New("значок Flaryo уже запущен")
	}
	trayInUse = true
	finished := make(chan struct{})
	trayDone = finished
	traySingleton.Unlock()
	ready := make(chan error, 1)
	go func() {
		defer func() {
			traySingleton.Lock()
			trayInUse, trayHandle = false, 0
			close(finished)
			traySingleton.Unlock()
		}()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if trDpiContext.Find() == nil {
			prev, _, _ := trDpiContext.Call(^uintptr(3))
			if prev != 0 {
				defer trDpiContext.Call(prev)
			}
		}
		module, _, _ := trayGetModule.Call(0)
		name := trayUTF16("EmberlaneNotifyWindow")
		class := trayWndClass{Proc: trayWndCallback, Module: module, ClassName: name}
		class.Size = uint32(unsafe.Sizeof(class))
		atom, _, _ := trayRegisterClass.Call(uintptr(unsafe.Pointer(&class)))
		if atom == 0 {
			ready <- errors.New("Windows не создала класс окна трея")
			return
		}
		defer trayUnregisterClass.Call(uintptr(unsafe.Pointer(name)), module)
		icon, _, _ := trayCreateIcon.Call(uintptr(unsafe.Pointer(&trayIcon[0])), uintptr(len(trayIcon)), 1, 0x00030000, 0, 0, 0)
		runtime.KeepAlive(trayIcon)
		if icon == 0 {
			ready <- errors.New("Windows не загрузила значок Flaryo")
			return
		}

		// A hidden top-level window receives Explorer's broadcast; message-only HWNDs do not.
		h, _, _ := trayCreateWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(trayUTF16("Emberlane"))), 0, 0, 0, 0, 0, 0, 0, module, 0)
		if h == 0 {
			trayDestroyIcon.Call(icon)
			ready <- errors.New("Windows не создала скрытое окно трея")
			return
		}
		event, _, _ := trayRegisterEvent.Call(uintptr(unsafe.Pointer(trayUTF16("TaskbarCreated"))))
		t := &trayState{window: h, icon: icon, taskbarCreated: event, actions: actions}
		trayActive = t
		defer func() { trayDestroyIcon.Call(t.icon) }()
		defer func() { t.remove(); trayActive = nil }()
		if !t.add() {
			trayDestroyWindow.Call(h)
			ready <- errors.New("Проводник Windows не добавил значок в трей")
			return
		}
		_, dpi, _ := trAnchor(t, 0, false)
		t.refreshIcon(dpi)
		traySingleton.Lock()
		trayHandle = h
		traySingleton.Unlock()
		ready <- nil
		var msg trayMessage
		for {
			n, _, _ := trayGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(n) <= 0 {
				break
			}
			if t.popup != nil && t.popup.pretranslate(t, &msg) {
				continue
			}
			trayTranslate.Call(uintptr(unsafe.Pointer(&msg)))
			trayDispatch.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}()
	return <-ready
}

func stopTray() {
	traySingleton.Lock()
	handle, done := trayHandle, trayDone
	traySingleton.Unlock()
	if handle == 0 || done == nil {
		return
	}
	trayPostMessage.Call(handle, trayWMClose, 0, 0)
	select {
	case <-done:
	case <-time.After(600 * time.Millisecond):
	}
}

func revealProfileImport() bool {
	find := trayUser.NewProc("FindWindowW")
	class := trayUTF16("EmberlaneNotifyWindow")
	title := trayUTF16("Emberlane")
	h, _, _ := find.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	if h == 0 {
		return false
	}
	ok, _, _ := trayPostMessage.Call(h, trayWMImport, 0, 0)
	return ok != 0
}
