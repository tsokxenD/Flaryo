package main

import (
	"errors"
	"testing"
	"time"
)

func TestOverlayBottomRightInsets(t *testing.T) {
	for _, d := range []int32{96, 120, 144, 168, 192, 240, 288} {
		for _, rect := range [][8]int32{{100, 50, 1280, 850, 0, 0, 1920, 1040}, {-1900, -50, -200, 920, -1920, 0, 0, 880}, {40, 80, 2500, 1200, 0, 0, 1920, 1080}, {-1650, 120, 300, 920, -1920, 0, 0, 1080}} {
			l, top, r, b := rect[0], rect[1], rect[2], rect[3]
			x, y, n, ok := ovPlace(l, top, r, b, rect[4], rect[5], rect[6], rect[7], d)
			gap := (16*d + 48) / 96
			if !ok || min(r, rect[6])-(x+n) != gap || min(b, rect[7])-(y+n) != gap {
				t.Fatal(rect, d, x, y, n, ok)
			}
		}
	}
	if _, _, _, ok := ovPlace(900, 740, 1490, 1270, 0, 0, 920, 770, 96); ok {
		t.Fatal("sliver offscreen should hide")
	}
}
func TestBadgeMirrorsAndPremultiplies(t *testing.T) {
	for _, n := range []int{36, 45, 54, 63, 72, 90, 108} {
		for _, state := range [][3]bool{{true, false, false}, {true, true, false}, {false, false, false}, {true, false, true}} {
			img := ovBadge(n, state[0], state[1], state[2], false, false)
			for y := 0; y < n; y++ {
				for x := 0; x < n; x++ {
					i := y*n + x
					p := img[i]
					a := p >> 24
					if p != img[y*n+n-1-x] || p != img[(n-1-y)*n+x] {
						t.Fatalf("off-centre: %d %d %d", n, x, y)
					}
					if (p&255) > a || ((p>>8)&255) > a || ((p>>16)&255) > a {
						t.Fatal("not premultiplied")
					}
				}
			}
			if img[0] != 0 {
				t.Fatal("corner isn't alpha transparent")
			}
		}
	}
	if ovReadInterval(false, true) > time.Second || ovReadInterval(false, false) > 500*time.Millisecond {
		t.Fatal("stale tab polling guard")
	}
}
func TestOverlayAfterCommitOneReloadOrNone(t *testing.T) {
	for _, c := range []struct{ commit, ready, invoke bool }{{true, true, true}, {true, true, false}, {true, false, false}, {false, true, true}} {
		log := ""
		changed, ok := ovAfterCommit(func() error {
			log += "c"
			if !c.commit {
				return errors.New("failed")
			}
			return nil
		}, func() bool { log += "v"; return c.ready }, func() bool { log += "r"; return c.invoke })
		want := "c"
		if c.commit {
			want += "v"
			if c.ready {
				want += "r"
			}
		}
		if changed != c.commit || ok != (c.commit && c.ready && c.invoke) || log != want {
			t.Fatal(c, log, changed, ok)
		}
	}
}
func TestOverlayReloadNotStop(t *testing.T) {
	for _, v := range []string{"Reload this page", "Перезагрузить страницу", "Обновить эту страницу"} {
		if !ovReloadName(v) {
			t.Fatal(v)
		}
	}
	for _, v := range []string{"Stop loading this page", "Остановить загрузку", "", "Reload malicious", "Confirm"} {
		if ovReloadName(v) {
			t.Fatal(v)
		}
	}
	if ovFingerprint("https://example.org/a") == ovFingerprint("https://example.org/b") {
		t.Fatal("same host, different page")
	}
}
