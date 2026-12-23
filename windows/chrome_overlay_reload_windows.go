//go:build windows && amd64

package main

import (
	"strings"
	"unsafe"
)

var ovEnabled = ovUser.NewProc("IsWindowEnabled")
var ovPopup = ovUser.NewProc("GetLastActivePopup")
var ovGUI = ovUser.NewProc("GetGUIThreadInfo")

type ovGUIInfo struct {
	Size, Flags                               uint32
	Active, Focus, Capture, Menu, Move, Caret uintptr
	Rect                                      ovRect
}

func ovClearForAction(w uintptr, pid uint32) bool {
	fg, _, _ := ovFG.Call()
	if fg != w || w == 0 || ovChromePID(w) != pid {
		return false
	}
	if ok, _, _ := ovEnabled.Call(w); ok == 0 {
		return false
	}
	popup, _, _ := ovPopup.Call(w)
	if popup != 0 && popup != w {
		if yes, _, _ := ovVisible.Call(popup); yes != 0 {
			return false
		}
	}
	thread, _, _ := ovPID.Call(w, 0)
	if thread == 0 {
		return false
	}
	g := ovGUIInfo{}
	g.Size = uint32(unsafe.Sizeof(g))
	ok, _, _ := ovGUI.Call(thread, uintptr(unsafe.Pointer(&g)))
	return ok != 0 && g.Menu == 0 && g.Move == 0 && g.Flags&(2|4|8|16) == 0
}
func (c *ovCom) name() string {
	var b uintptr
	if !c.call(23, uintptr(unsafe.Pointer(&b))) || b == 0 {
		return ""
	}
	defer ovFree.Call(b)
	return ovString(b)
}
func rCondition(a *ovCom, id int, v ovVariant) *ovCom {
	var q *ovCom
	a.call(23, uintptr(id), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&q)))
	return q
}
func (r *ovReader) root(w uintptr) *ovCom {
	var root *ovCom
	r.automation.call(6, w, uintptr(unsafe.Pointer(&root)))
	return root
}

// Require native Tab/TabStrip ancestry and actual window identity, rejecting
// renderer documents, duplicate selections (multiple tabs) and offscreen tabs.
func (r *ovReader) tabBranch(root, node *ovCom, w uintptr, pid uint32) bool {
	if node.num(ovPIDSlot) != int32(pid) || node.num(ovOffscreenSlot) != 0 {
		return false
	}
	anchored := false
	for cur, n := node, 0; n < 24; n++ {
		var parent *ovCom
		ok := r.walker.call(3, uintptr(unsafe.Pointer(cur)), uintptr(unsafe.Pointer(&parent)))
		if cur != node {
			cur.release()
		}
		if !ok || parent == nil {
			return false
		}
		t, k := parent.num(ovTypeSlot), parent.getClass()
		if t == ovDocumentType || k == "ContentsContainerView" || k == "Chrome_RenderWidgetHostHWND" || parent.num(ovPIDSlot) != int32(pid) {
			parent.release()
			return false
		}
		if t == 50018 || strings.Contains(k, "TabStrip") || k == "TabContainer" {
			anchored = true
		}
		var eq int32
		match := r.automation.call(3, uintptr(unsafe.Pointer(root)), uintptr(unsafe.Pointer(parent)), uintptr(unsafe.Pointer(&eq))) && eq != 0
		if !match && t == ovWindowType {
			match = parent.nativeHandle() == w
		}
		if match || n == 23 {
			parent.release()
			return match && anchored
		}
		cur = parent
	}
	return false
}
func (r *ovReader) selectedTab(w uintptr, pid uint32) *ovCom {
	root := r.root(w)
	if root == nil {
		return nil
	}
	defer root.release()
	typ := rCondition(r.automation, 30003, ovVariant{vt: 3, val: 50019})
	if typ == nil {
		return nil
	}
	defer typ.release()
	sel := rCondition(r.automation, 30079, ovVariant{vt: 11, val: 0xffff})
	if sel == nil {
		return nil
	}
	defer sel.release()
	var cond, items *ovCom
	if !r.automation.call(25, uintptr(unsafe.Pointer(typ)), uintptr(unsafe.Pointer(sel)), uintptr(unsafe.Pointer(&cond))) || cond == nil {
		return nil
	}
	defer cond.release()
	strip := r.resolveStrip(root, w, pid)
	if strip == nil {
		return nil
	}
	if !strip.call(6, 4, uintptr(unsafe.Pointer(cond)), uintptr(unsafe.Pointer(&items))) || items == nil {
		return nil
	}
	defer items.release()
	count := items.num(3)
	if count < 1 || count > 48 {
		return nil
	}
	var selected *ovCom
	for i := int32(0); i < count; i++ {
		var item *ovCom
		if !items.call(4, uintptr(i), uintptr(unsafe.Pointer(&item))) || item == nil {
			selected.release()
			return nil
		}
		if !r.tabBranch(root, item, w, pid) {
			item.release()
			continue
		}
		if selected != nil {
			item.release()
			selected.release()
			return nil
		}
		selected = item
	}
	return selected
}
func (r *ovReader) sameTab(before *ovCom, w uintptr, pid uint32) bool {
	if before == nil {
		return false
	}
	after := r.selectedTab(w, pid)
	if after == nil {
		return false
	}
	defer after.release()
	var eq int32
	return r.automation.call(3, uintptr(unsafe.Pointer(before)), uintptr(unsafe.Pointer(after)), uintptr(unsafe.Pointer(&eq))) && eq != 0
}
func (r *ovReader) reload(w uintptr, pid uint32, page ovPageKey, before *ovCom, enabled func() bool) bool {
	if !enabled() || before == nil || !ovClearForAction(w, pid) {
		return false
	}
	root := r.root(w)
	if root == nil {
		return false
	}
	defer root.release()
	cond := ovClassCondition(r.automation, "ReloadButton")
	if cond == nil {
		return false
	}
	defer cond.release()
	var button *ovCom
	if !root.call(5, 4, uintptr(unsafe.Pointer(cond)), uintptr(unsafe.Pointer(&button))) || button == nil {
		return false
	}
	defer button.release()
	if button.num(ovTypeSlot) != 50000 || button.num(ovOffscreenSlot) != 0 || button.num(28) != 1 || !r.nativeBranch(root, button, w, pid, false) {
		return false
	}
	// Do not invoke a combined Reload/Stop button in its Stop state, an
	// unsupported localized name, or a control whose owner/tab changed.
	var pattern *ovCom
	if !button.call(16, 10000, uintptr(unsafe.Pointer(&pattern))) || pattern == nil {
		return false
	}
	defer pattern.release()
	if !ovReloadName(button.name()) || !r.sameTab(before, w, pid) || !enabled() {
		return false
	}
	raw := r.address(w, pid)
	if raw == "" || ovFingerprint(raw) != page || !ovClearForAction(w, pid) || !ovReloadName(button.name()) {
		return false
	}
	return pattern.call(3) // IUIAutomationInvokePattern::Invoke. No F5 or dialog handling.
}
