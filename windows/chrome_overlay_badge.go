package main

import "math"

// Ordered DIP insets from the visible Chrome client, including negative-origin monitors.
func ovPlace(left, top, right, bottom, workL, workT, workR, workB, dpi int32) (x, y, side int32, ok bool) {
	if dpi < 72 || dpi > 768 {
		dpi = 96
	}
	sc := func(v int32) int32 { return (v*dpi + 48) / 96 }
	l, t, r, b := max(left, workL), max(top, workT), min(right, workR), min(bottom, workB)
	if r-l < sc(220) || b-t < sc(160) {
		return
	}
	side = sc(36)
	gap := sc(16)
	return r - side - gap, b - side - gap, side, true
}

type ovInk struct{ r, g, b, a float64 }

func ovMix(a, b ovInk, k float64) ovInk {
	return ovInk{a.r + (b.r-a.r)*k, a.g + (b.g-a.g)*k, a.b + (b.b-a.b)*k, a.a + (b.a-a.a)*k}
}
func ovClamp(s float64) float64                  { return math.Max(0, math.Min(1, s)) }
func ovCoverage(distance, scale float64) float64 { return ovClamp(0.5 - distance*scale) }

// Generate the actual alpha-composited button, not an upscaled bitmap. The
// two round-ended strokes share one optical centre at every monitor scale.
func ovBadge(n int, hasHost, direct, hover, pressed, failed bool) []uint32 {
	if n < 5 || n > 320 {
		return nil
	}
	s := float64(n) / 36
	body := ovInk{41, 41, 43, 239}
	rim := ovInk{112, 105, 99, 244}
	glyph := ovInk{254, 178, 123, 255}
	if direct {
		body = ovInk{50, 37, 31, 243}
		rim = ovInk{168, 108, 72, 250}
		glyph = ovInk{255, 201, 164, 255}
	}
	if hover {
		body = ovMix(body, ovInk{85, 74, 66, 255}, .42)
		rim = ovMix(rim, glyph, .4)
	}
	if pressed {
		body = ovInk{70, 50, 39, 247}
	}
	if !hasHost {
		glyph = ovInk{188, 188, 188, 245}
		rim = ovInk{103, 103, 104, 239}
	}
	if failed {
		glyph = ovInk{255, 157, 147, 255}
	}
	out := make([]uint32, n*n)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			dx := (float64(x)+.5)/s - 18
			dy := (float64(y)+.5)/s - 18
			radius := math.Hypot(dx, dy)
			edge := ovCoverage(radius-17.5, s)
			if edge == 0 {
				continue
			}
			c := ovMix(rim, body, ovCoverage(radius-16.45, s))
			g := math.Hypot(math.Max(math.Abs(dx)-5.1, 0), dy) - 1.08
			if !direct {
				g = math.Min(g, math.Hypot(math.Max(math.Abs(dy)-5.1, 0), dx)-1.08)
			}
			if !hasHost {
				g = math.Min(math.Hypot(dx-3.6, dy), math.Min(math.Hypot(dx, dy), math.Hypot(dx+3.6, dy))) - 1.0
			}
			c = ovMix(c, glyph, ovCoverage(g, s))
			alpha := c.a * edge / 255
			to := func(v float64) uint32 { return uint32(math.Floor(v + .5)) }
			out[y*n+x] = to(255*alpha)<<24 | to(c.r*alpha)<<16 | to(c.g*alpha)<<8 | to(c.b*alpha)
		}
	}
	return out
}
