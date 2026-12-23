//go:build windows && amd64

package main

import (
	"runtime"
	"unsafe"
)

var (
	ovMemDC    = ovGDI.NewProc("CreateCompatibleDC")
	ovDeleteDC = ovGDI.NewProc("DeleteDC")
	ovDIB      = ovGDI.NewProc("CreateDIBSection")
	ovUpdate   = ovUser.NewProc("UpdateLayeredWindow")
)

type ovBitmapInfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, ImageSize uint32
	X, Y                   int32
	Used, Important        uint32
	Table                  uint32
}
type ovBlend struct{ Op, Flags, Alpha, Format byte }

func (s *ovState) drawLayer(n int32) bool {
	if s.layerFailed || n < 5 {
		return false
	}
	known, direct := s.paintGlyph()
	pix := ovBadge(int(n), known, direct, s.hover && s.host != "", s.armed, s.failed)
	if len(pix) == 0 {
		return false
	}
	dc, _, _ := ovMemDC.Call(0)
	if dc == 0 {
		return false
	}
	defer ovDeleteDC.Call(dc)
	bi := ovBitmapInfo{Size: 40, Width: n, Height: -n, Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bitmap, _, _ := ovDIB.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bitmap == 0 {
		return false
	}
	defer ovDelete.Call(bitmap)
	if bits == nil {
		return false
	}
	copy(unsafe.Slice((*uint32)(bits), len(pix)), pix)
	old, _, _ := ovSelect.Call(dc, bitmap)
	if old == 0 || old == ^uintptr(0) {
		return false
	}
	defer ovSelect.Call(dc, old)
	size := trayPoint{X: n, Y: n}
	origin := trayPoint{}
	blend := ovBlend{Alpha: 255, Format: 1}
	ok, _, _ := ovUpdate.Call(s.win, 0, 0, uintptr(unsafe.Pointer(&size)), dc, uintptr(unsafe.Pointer(&origin)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	runtime.KeepAlive(pix)
	return ok != 0
}
func (s *ovState) fallback(n int32) {
	if !s.layerFailed {
		s.layerFailed = true
		prev, _, _ := ovStyle.Call(s.win, ^uintptr(19))
		ovSetStyle.Call(s.win, ^uintptr(19), prev&^uintptr(0x80000))
	}
	if r, _, _ := ovRound.Call(0, 0, uintptr(n+1), uintptr(n+1), uintptr(n), uintptr(n)); r != 0 {
		if ok, _, _ := ovSetRgn.Call(s.win, r, 0); ok == 0 {
			ovDelete.Call(r)
		}
	}
}
