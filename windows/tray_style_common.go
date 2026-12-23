package main

import (
	"encoding/binary"
	"math"
)

type trayRGB struct{ R, G, B byte }
type trayPalette struct{ bg, text, soft, hover, accent, disabled trayRGB }

func trayColors(light bool) trayPalette {
	if light {
		return trayPalette{trayRGB{250, 249, 247}, trayRGB{42, 41, 38}, trayRGB{102, 99, 93}, trayRGB{248, 232, 219}, trayRGB{171, 76, 19}, trayRGB{151, 148, 142}}
	}
	return trayPalette{trayRGB{34, 35, 36}, trayRGB{239, 238, 235}, trayRGB{180, 177, 170}, trayRGB{66, 52, 43}, trayRGB{255, 171, 108}, trayRGB{115, 114, 110}}
}
func trayDip(v, d int32) int32 { return (v*d + 48) / 96 }
func trayIconFrame(b []byte, size int) []byte {
	if len(b) < 6 || binary.LittleEndian.Uint16(b[2:4]) != 1 {
		return nil
	}
	count := int(binary.LittleEndian.Uint16(b[4:]))
	if count < 1 || count > 100 || len(b) < 6+count*16 {
		return nil
	}
	var out []byte
	best := 99999
	for i := 0; i < count; i++ {
		p := b[6+16*i:]
		n := int(p[0])
		if n == 0 {
			n = 256
		}
		score := n - size
		if score < 0 {
			score = 1000 - score
		}
		length, off := int(binary.LittleEndian.Uint32(p[8:])), int(binary.LittleEndian.Uint32(p[12:]))
		if off < 6+16*count || length < 1 || off > len(b) || length > len(b)-off || score >= best {
			continue
		}
		best = score
		out = b[off : off+length]
	}
	return out
}
func trayPerform(action uintptr, startup, canStart bool, show, toggle, quit func(), set func(bool) error) error {
	switch action {
	case trayActionOpen:
		if show != nil {
			show()
		}
	case trayActionConnect:
		if toggle != nil {
			toggle()
		}
	case trayActionQuit:
		if quit != nil {
			quit()
		}
	case trayActionStartup:
		if canStart && set != nil {
			return set(!startup)
		}
	}
	return nil
}
func (rgb trayRGB) bgr() uintptr { return uintptr(rgb.R) | uintptr(rgb.G)<<8 | uintptr(rgb.B)<<16 }
func traySegment(x, y, a, b, c, d float64) float64 {
	u, v := c-a, d-b
	k := math.Max(0, math.Min(1, ((x-a)*u+(y-b)*v)/(u*u+v*v)))
	return math.Hypot(x-a-k*u, y-b-k*v)
}
func trayGlyph(id uintptr, n int, fg, bg trayRGB, check bool) []uint32 {
	if n < 4 || n > 160 {
		return nil
	}
	pic := make([]uint32, n*n)
	for j := 0; j < n; j++ {
		for i := 0; i < n; i++ {
			sc := float64(n) / 20
			x, y := (float64(i)+.5)/sc, (float64(j)+.5)/sc
			d := 100.
			line := func(a, b, c, e float64) { d = math.Min(d, traySegment(x, y, a, b, c, e)) }
			switch id {
			case trayActionOpen:
				line(3, 4, 17, 4)
				line(17, 4, 17, 16)
				line(17, 16, 3, 16)
				line(3, 16, 3, 4)
				line(3, 8, 17, 8)
			case trayActionConnect:
				if y > 5 || math.Abs(x-10) > 3.2 {
					d = math.Abs(math.Hypot(x-10, y-10.8) - 6.5)
				}
				line(10, 2.8, 10, 10)
			case trayActionStartup:
				d = math.Min(math.Abs(math.Hypot(x-6, y-10)-4.7), math.Abs(math.Hypot(x-14, y-10)-4.7))
				if x >= 6 && x <= 14 {
					d = math.Min(math.Abs(y-5.3), math.Abs(y-14.7))
				}
				cx := 6.
				if check {
					cx = 14
				}
				d = math.Min(d, math.Max(0, math.Hypot(x-cx, y-10)-1.5))
			case trayActionQuit:
				line(9, 3, 3, 3)
				line(3, 3, 3, 17)
				line(3, 17, 9, 17)
				line(9, 10, 17, 10)
				line(14, 7, 17, 10)
				line(14, 13, 17, 10)
			}
			k := math.Max(0, math.Min(1, .5-(d-.85)*sc))
			mix := func(a, b byte) uint32 { return uint32(math.Round(float64(a) + (float64(b)-float64(a))*k)) }
			pic[j*n+i] = mix(bg.R, fg.R)<<16 | mix(bg.G, fg.G)<<8 | mix(bg.B, fg.B)
		}
	}
	return pic
}

func trayCanDisconnect(owned, desired, inUse bool) bool { return owned || (desired && inUse) }
func (a *application) trayCanDisconnect() bool {
	return trayCanDisconnect(a.ownership.owns(), a.desired.Load(), a.tor.inUse())
}

func trayVisualState(want, owns bool, stage string) uint32 {
	if want && owns && stage == "ready" {
		return 2
	}
	if want && (stage == "ready" || stage == "bridge" || stage == "connecting") {
		return 1
	}
	return 0
}
func trayVisualTip(s uint32) string {
	switch s {
	case 2:
		return "Emberlane · Подключено"
	case 1:
		return "Emberlane · Подключение"
	}
	return "Emberlane · Не подключено"
}
