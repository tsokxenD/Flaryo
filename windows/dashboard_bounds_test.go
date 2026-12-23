package main

import "testing"

func TestCompactOnboardingExpansion(t *testing.T) {
	for _, w := range []dashBox{{0, 0, 1920, 1040}, {-1920, -120, 1920, 1040}, {0, 0, 640, 440}, {-330, 0, 328, 330}} {
		for _, dpi := range []int{96, 120, 144, 192, 288} {
			a, b := dashBoundedBounds(w, dpi, true), dashBoundedBounds(w, dpi, false)
			if a.W > b.W || a.H > b.H {
				t.Fatal("invalid setup dimensions")
			}
			last := a
			for i := 0; i <= 30; i++ {
				n := dashTween(a, b, float64(i)/30)
				if n.X < w.X || n.Y < w.Y || n.X+n.W > w.X+w.W || n.Y+n.H > w.Y+w.H || n.W < last.W || n.H < last.H {
					t.Fatal("outside work area or jumps", w, dpi, i, n)
				}
				last = n
			}
			if last != b || dashTween(a, b, 0) != a {
				t.Fatal("window animation did not land on target")
			}
		}
	}
}
