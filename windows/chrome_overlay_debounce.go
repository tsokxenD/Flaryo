package main

import "time"

// Presentation only: no address, tab token, HWND or click permission is retained.
// A transient accessibility miss must disable the action immediately, not flash
// an ellipsis for a single frame. Never extend grace on repeated misses.
type ovGlyphHold struct {
	until        time.Time
	direct, hold bool
}

const ovGlyphGrace = 800 * time.Millisecond

func (g *ovGlyphHold) miss(now time.Time, hadHost, wasDirect bool) {
	if hadHost {
		g.until = now.Add(ovGlyphGrace)
		g.direct = wasDirect
		g.hold = true
	}
}
func (g ovGlyphHold) glyph(now time.Time, canAct, direct bool) (bool, bool) {
	if canAct {
		return true, direct
	}
	if g.hold && now.Before(g.until) {
		return true, g.direct
	}
	return false, false
}
