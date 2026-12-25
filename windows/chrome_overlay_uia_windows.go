//go:build windows && amd64

package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Windows SDK UIAutomationClient.h ABI, x64 (VARIANT is passed by reference).
// Only public, read-only UI Automation properties of the native Chrome toolbar
// are requested. No keyboard events, DevTools, clipboard, hooks or page script.
var (
	ovOle       = syscall.NewLazyDLL("ole32.dll")
	ovAuto      = syscall.NewLazyDLL("oleaut32.dll")
	ovInitCOM   = ovOle.NewProc("CoInitializeEx")
	ovFreeCOM   = ovOle.NewProc("CoUninitialize")
	ovCreateCOM = ovOle.NewProc("CoCreateInstance")
	ovAlloc     = ovAuto.NewProc("SysAllocString")
	ovFree      = ovAuto.NewProc("SysFreeString")
	ovLength    = ovAuto.NewProc("SysStringLen")
	ovClear     = ovAuto.NewProc("VariantClear")
	ovIDN       = syscall.NewLazyDLL("normaliz.dll").NewProc("IdnToAscii")
	ovClsid     = syscall.GUID{Data1: 0xff48dba4, Data2: 0x60ef, Data3: 0x4201, Data4: [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	ovValueIID  = syscall.GUID{Data1: 0xa94cd8b1, Data2: 0x0844, Data3: 0x4cd6, Data4: [8]byte{0x9d, 0x2d, 0x64, 0x05, 0x37, 0xab, 0x39, 0xe9}}
	ovIID       = syscall.GUID{Data1: 0x30cbe57d, Data2: 0xd9d0, Data3: 0x452a, Data4: [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
)

type ovCom struct{ vtbl *[96]uintptr }
type ovVariant struct {
	vt, r1, r2, r3 uint16
	val, extra     uintptr
}

//go:uintptrescapes
func (c *ovCom) call(slot int, args ...uintptr) bool {
	if c == nil {
		return false
	}
	a := append([]uintptr{uintptr(unsafe.Pointer(c))}, args...)
	r, _, _ := syscall.SyscallN(c.vtbl[slot], a...)
	return int32(r) >= 0
}
func (c *ovCom) release() {
	if c != nil {
		c.call(2)
	}
}
func (c *ovCom) num(slot int) int32 {
	var v int32
	if !c.call(slot, uintptr(unsafe.Pointer(&v))) {
		return -1
	}
	return v
}
func ovString(v uintptr) string {
	if v == 0 {
		return ""
	}
	n, _, _ := ovLength.Call(v)
	if n == 0 || n > 32768 {
		return ""
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(v)), int(n)))
}
func ovASCII(h string) string {
	for _, r := range h {
		if r > 127 {
			p, e := syscall.UTF16FromString(h)
			if e != nil {
				return ""
			}
			var b [256]uint16
			n, _, _ := ovIDN.Call(2, uintptr(unsafe.Pointer(&p[0])), uintptr(len(p)-1), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
			if n == 0 || n > 255 {
				return ""
			}
			return syscall.UTF16ToString(b[:n])
		}
	}
	return h
}

const (
	ovPIDSlot        = 20
	ovTypeSlot       = 21
	ovFocusSlot      = 26
	ovClassSlot      = 30
	ovPasswordSlot   = 35
	ovNativeHWNDSlot = 36
	ovOffscreenSlot  = 38
	ovEditType       = 50004
	ovToolbarType    = 50021
	ovDocumentType   = 50030
	ovWindowType     = 50032
)

func (c *ovCom) getClass() string {
	var bs uintptr
	if !c.call(ovClassSlot, uintptr(unsafe.Pointer(&bs))) || bs == 0 {
		return ""
	}
	defer ovFree.Call(bs)
	return ovString(bs)
}
func (c *ovCom) nativeHandle() uintptr {
	var h uintptr
	if !c.call(ovNativeHWNDSlot, uintptr(unsafe.Pointer(&h))) {
		return 0
	}
	return h
}

type ovReader struct {
	tabs                                                    [3]ovTabRecord
	seq                                                     uint64
	strip                                                   *ovCom
	noTabWin                                                uintptr
	nextTab                                                 time.Time
	automation, condition, location, editType, walker, edit *ovCom
	hwnd                                                    uintptr
	pid                                                     uint32
}

func newOvReader() *ovReader {
	r := new(ovReader)
	if h, _, _ := ovCreateCOM.Call(uintptr(unsafe.Pointer(&ovClsid)), 0, 1, uintptr(unsafe.Pointer(&ovIID)), uintptr(unsafe.Pointer(&r.automation))); int32(h) < 0 {
		return r
	}
	r.condition = ovClassCondition(r.automation, "OmniboxViewViews")
	r.location = ovClassCondition(r.automation, "LocationBarView")
	v := ovVariant{vt: 3, val: ovEditType} // VT_I4 / UIA_ControlTypePropertyId
	r.automation.call(23, 30003, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&r.editType)))
	r.automation.call(16, uintptr(unsafe.Pointer(&r.walker)))
	return r
}
func ovClassCondition(a *ovCom, name string) *ovCom { return ovStringCondition(a, 30012, name) }
func ovStringCondition(a *ovCom, prop uintptr, name string) *ovCom {
	bs, _, _ := ovAlloc.Call(uintptr(unsafe.Pointer(trayUTF16(name))))
	if bs == 0 {
		return nil
	}
	defer ovFree.Call(bs)
	v := ovVariant{vt: 8, val: bs}
	var cond *ovCom
	a.call(23, prop, uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&cond)))
	return cond
}
func (r *ovReader) forget() { r.forgetTabs(); r.edit.release(); r.edit = nil; r.hwnd = 0; r.pid = 0 }
func (r *ovReader) close() {
	r.forget()
	r.walker.release()
	r.condition.release()
	r.location.release()
	r.editType.release()
	r.automation.release()
}

// Verify the same browser HWND + PID and a positively identified native chrome
// branch. A DOM element labelled like our omnibox is rejected, as are controls
// mixed into a web document or hosted by another process.
func (r *ovReader) nativeBranch(root, node *ovCom, hwnd uintptr, pid uint32, anchor bool) bool {
	if node.num(ovPIDSlot) != int32(pid) {
		return false
	}
	for cur, n := node, 0; n < 24; n++ {
		var parent *ovCom
		ok := r.walker.call(3, uintptr(unsafe.Pointer(cur)), uintptr(unsafe.Pointer(&parent)))
		if cur != node {
			cur.release()
		}
		if !ok || parent == nil {
			return false
		}
		control, klass := parent.num(ovTypeSlot), parent.getClass()
		if control == ovDocumentType || klass == "ContentsContainerView" || klass == "Chrome_RenderWidgetHostHWND" || parent.num(ovPIDSlot) != int32(pid) {
			parent.release()
			return false
		}
		if control == ovToolbarType || klass == "ToolbarView" || klass == "LocationBarView" {
			anchor = true
		}
		var same int32
		match := r.automation.call(3, uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(parent)), uintptr(unsafe.Pointer(&same))) && same != 0
		if !match && control == ovWindowType {
			match = parent.nativeHandle() == hwnd
		}
		if match {
			parent.release()
			return anchor
		}
		if n == 23 {
			parent.release()
			return false
		}
		cur = parent
	}
	return false
}
func (r *ovReader) nativeEdit(root, edit *ovCom, hwnd uintptr, pid uint32) bool {
	return edit.num(ovTypeSlot) == ovEditType && edit.num(ovPasswordSlot) == 0 &&
		edit.num(ovOffscreenSlot) == 0 && r.nativeBranch(root, edit, hwnd, pid, false)
}
func (r *ovReader) find(hwnd uintptr, pid uint32) *ovCom {
	if r.automation == nil || r.walker == nil {
		return nil
	}
	var root, edit *ovCom
	if !r.automation.call(6, hwnd, uintptr(unsafe.Pointer(&root))) || root == nil {
		return nil
	}
	defer root.release()
	// Prefer Chromium's locale-independent OmniboxViewViews accessibility class.
	if r.condition != nil && root.call(5, 4, uintptr(unsafe.Pointer(r.condition)), uintptr(unsafe.Pointer(&edit))) && edit != nil {
		if r.nativeEdit(root, edit, hwnd, pid) {
			return edit
		}
		edit.release()
	}
	// Native address-bar IDs exposed by Gecko and some Chromium providers.
	// Never use a localized heuristic such as the first edit with an address-like
	// value; reject page content even if it advertises a matching accessibility ID.
	for _, id := range []string{"urlbar-input", "addressEditBox", "address-bar-input"} {
		cond := ovStringCondition(r.automation, 30011, id)
		if cond == nil {
			continue
		}
		edit = nil
		ok := root.call(5, 4, uintptr(unsafe.Pointer(cond)), uintptr(unsafe.Pointer(&edit)))
		cond.release()
		if ok && edit != nil {
			if r.nativeEdit(root, edit, hwnd, pid) {
				return edit
			}
			edit.release()
		}
	}
	// Some UIA providers report the edit as a generic text field. Accept only
	// the sole edit under a verified native LocationBarView, never an arbitrary
	// editable field or a locale-dependent name picked from the document.
	if r.location == nil || r.editType == nil {
		return nil
	}
	var loc, array *ovCom
	if !root.call(5, 4, uintptr(unsafe.Pointer(r.location)), uintptr(unsafe.Pointer(&loc))) || loc == nil {
		return nil
	}
	defer loc.release()
	if !r.nativeBranch(root, loc, hwnd, pid, true) {
		return nil
	}
	if !loc.call(6, 4, uintptr(unsafe.Pointer(r.editType)), uintptr(unsafe.Pointer(&array))) || array == nil {
		return nil
	}
	defer array.release()
	if array.num(3) != 1 {
		return nil
	}
	edit = nil
	if !array.call(4, 0, uintptr(unsafe.Pointer(&edit))) || edit == nil {
		return nil
	}
	if r.nativeEdit(root, edit, hwnd, pid) {
		return edit
	}
	edit.release()
	return nil
}

func ovEditRaw(edit *ovCom) string {
	// Read the documented UIA TextValue, or the same ValuePattern getter if
	// the client's IUIAutomationElement property map does not surface it.
	var v ovVariant
	ok := edit.call(10, 30045, uintptr(unsafe.Pointer(&v)))
	if ok && v.vt == 8 {
		url := ovString(v.val)
		ovClear.Call(uintptr(unsafe.Pointer(&v)))
		if url != "" {
			return url
		}
	} else {
		ovClear.Call(uintptr(unsafe.Pointer(&v)))
	}
	var pattern *ovCom
	if !edit.call(14, 10002, uintptr(unsafe.Pointer(&ovValueIID)), uintptr(unsafe.Pointer(&pattern))) || pattern == nil {
		return ""
	}
	defer pattern.release()
	var bs uintptr
	if !pattern.call(4, uintptr(unsafe.Pointer(&bs))) || bs == 0 {
		return ""
	}
	defer ovFree.Call(bs)
	return ovString(bs)
}
func (r *ovReader) domain(hwnd uintptr, pid uint32) string {
	return overlayDomain(r.address(hwnd, pid), ovASCII)
}
func (r *ovReader) address(hwnd uintptr, pid uint32) string {
	if r.hwnd != hwnd || r.pid != pid || r.edit == nil {
		r.forget()
		r.hwnd = hwnd
		r.pid = pid
		r.edit = r.find(hwnd, pid)
	}
	if r.edit == nil {
		return ""
	}
	focus := r.edit.num(ovFocusSlot)
	offscreen := r.edit.num(ovOffscreenSlot)
	if focus < 0 || offscreen < 0 {
		r.forget()
		return ""
	}
	if focus != 0 || offscreen != 0 {
		return ""
	} // unsubmitted omnibox draft, or hidden
	return ovEditRaw(r.edit)
}

type ovRequest struct {
	token  uint64
	hover  bool
	window uintptr
	turn   uint64
	pid    uint32
	host   string
	page   ovPageKey
	click  bool
}
type ovResult struct {
	token                      uint64
	window                     uintptr
	turn                       uint64
	click                      bool
	host                       string
	direct, failed, reloadMiss bool
	page                       ovPageKey
}

func ovWork(req <-chan ovRequest, out chan<- ovResult, stop <-chan struct{}, enabled func() bool, direct func(string) bool, toggle func(string) (bool, error), notify uintptr) {
	var r *ovReader
	var initialized, available bool
	defer func() {
		if r != nil {
			r.close()
		}
		if available {
			ovFreeCOM.Call()
		}
		if initialized {
			runtime.UnlockOSThread()
		}
	}()
	for {
		select {
		case <-stop:
			return
		case q := <-req:
			z := ovResult{window: q.window, turn: q.turn, click: q.click}
			if q.window == 0 || !enabled() {
				if r != nil {
					r.forget()
				}
			} else if w, _, _ := ovFG.Call(); w == q.window {
				if !initialized {
					runtime.LockOSThread()
					initialized = true
					hr, _, _ := ovInitCOM.Call(0, 0)
					available = int32(hr) >= 0
				}
				if available && r == nil {
					r = newOvReader()
					if r.automation == nil || r.walker == nil {
						r.close()
						r = nil
					}
				}
				if r != nil {
					raw := r.address(w, q.pid)
					h := overlayDomain(raw, ovASCII)
					z.page = ovFingerprint(raw)
					// Revalidate native foreground after potentially blocking COM calls.
					current, _, _ := ovFG.Call()
					if h != "" && current == w && enabled() {
						z.host = h
						z.direct = direct(h)
						if !q.click {
							z.token = r.record(w, q.pid, q.turn, z.page, q.hover)
						} else {
							z.token = q.token
						}
						if q.click && q.host == h && q.page == z.page && ovClearForAction(w, q.pid) {
							if _, _, _, visible := ovCoordinates(w); visible {
								before := r.bound(q)
								same := before != nil && r.sameTab(before, w, q.pid)
								// Read a fresh address again after tab lookup before committing any rule.
								if ovPermitToggle(q.token, same) && q.page == ovFingerprint(r.address(w, q.pid)) && ovClearForAction(w, q.pid) && enabled() {
									changed, reloaded := ovAfterCommit(func() error {
										state, err := toggle(h)
										if err == nil {
											z.direct = state
										}
										return err
									}, func() bool { return before != nil }, func() bool { return r.reload(w, q.pid, q.page, before, enabled) })
									z.failed = !changed
									z.reloadMiss = changed && !reloaded
								}
								before.release()
							}
						}
					}
				}
			}
			select {
			case out <- z:
				trayPostMessage.Call(notify, ovWorkerMsg, 0, 0)
			case <-stop:
				return
			}
		}
	}
}
