package main

import (
	"testing"
	"time"
)

func TestOverlayMissingAddressDoesNotFlashOrAct(t *testing.T) {
	start := time.Unix(100, 0)
	var glyph ovGlyphHold
	glyph.miss(start, true, true)
	// Even though the minus remains painted, there is no binding/address/token in this state.
	if known, direct := glyph.glyph(start.Add(200*time.Millisecond), false, false); !known || !direct {
		t.Fatal("brief miss flickered")
	}
	glyph.miss(start.Add(400*time.Millisecond), false, false)
	if known, _ := glyph.glyph(start.Add(ovGlyphGrace), false, false); known {
		t.Fatal("repeated failures extended old state")
	}
	if known, direct := glyph.glyph(start, true, false); !known || direct {
		t.Fatal("new confirmed site did not win")
	}
	glyph = ovGlyphHold{}
	if known, _ := glyph.glyph(start, false, false); known {
		t.Fatal("selection change retained visual")
	}
}
