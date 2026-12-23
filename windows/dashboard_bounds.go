package main

import "math"

type dashBox struct{ X, Y, W, H int }

func dashBoundedBounds(work dashBox, dpi int, compact bool) dashBox {
	if dpi < 72 || dpi > 768 {
		dpi = 96
	}
	if work.W < 1 || work.H < 1 {
		work = dashBox{0, 0, 1080, 720}
	}
	scale := func(n int) int { return (n*dpi + 48) / 96 }
	width, height := 1140, 720
	if compact {
		width, height = 514, 474
	} // outer Win32 size; allow for the native title bar
	margin := scale(10)
	w := min(scale(width), max(1, work.W-2*margin))
	h := min(scale(height), max(1, work.H-2*margin))
	return dashBox{work.X + (work.W-w)/2, work.Y + (work.H-h)/2, w, h}
}
func dashTween(from, to dashBox, t float64) dashBox {
	if t <= 0 {
		return from
	}
	if t >= 1 {
		return to
	}
	t = t * t * t * (t*(6*t-15) + 10)
	blend := func(a, b int) int { return int(math.Round(float64(a) + (float64(b)-float64(a))*t)) }
	return dashBox{blend(from.X, to.X), blend(from.Y, to.Y), blend(from.W, to.W), blend(from.H, to.H)}
}
