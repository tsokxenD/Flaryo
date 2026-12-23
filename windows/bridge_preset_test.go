package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestPublicBridgePairAndManualPrecedence(t *testing.T) {
	lines, manual, e := preferredBridgeLines("")
	if e != nil || manual || len(lines) != 2 {
		t.Fatal("expected built-in public pair")
	}
	if d := fmt.Sprintf("%x", sha256.Sum256([]byte(publicWebTunnelPair))); d != "45fad80f8c5cd8efbb784b9e1aebb7eaecfcfc746f53c4dbbb22dcfab7f8d767" {
		t.Fatal("public pair changed unexpectedly")
	}
	manualLines, manual, e := preferredBridgeLines(fixtureBridge)
	if e != nil || !manual || len(manualLines) != 1 || manualLines[0] != fixtureBridge {
		t.Fatal("overrode user")
	}
	if _, manual, e := preferredBridgeLines("invalid custom"); e == nil || !manual {
		t.Fatal("invalid override must not select unrelated bridges")
	}
	f := newBridgeCandidates(append(append([]string{}, lines...), fixtureBridge), lines)
	if len(f) != 1 || f[0] != fixtureBridge {
		t.Fatal("duplicate previously tried preset")
	}
	ctx, cancel := context.WithCancel(context.Background())
	if !mayFallBackFromPreferred(ctx, false, true) || mayFallBackFromPreferred(ctx, true, true) || mayFallBackFromPreferred(ctx, false, false) {
		t.Fatal("unjustified fallback")
	}
	cancel()
	if mayFallBackFromPreferred(ctx, false, true) {
		t.Fatal("fallback after stop")
	}
}
