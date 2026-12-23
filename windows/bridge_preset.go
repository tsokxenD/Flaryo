package main

import (
	"context"
	_ "embed"
	"errors"
	"strings"
)

// These public presets are deliberately shipped with the Windows executable;
// they are never taken from a profile or sent to a directory to select them.
//
//go:embed assets/webtunnel-defaults.txt
var publicWebTunnelPair string

func preferredBridgeLines(custom string) ([]string, bool, error) {
	manual := strings.TrimSpace(custom) != ""
	raw := custom
	if !manual {
		raw = publicWebTunnelPair
	}
	lines, e := bridgeLines(raw)
	if e != nil || len(lines) == 0 || (!manual && len(lines) != 2) {
		return nil, manual, errors.New("invalid WebTunnel preset")
	}
	if !manual {
		a, b := strings.Fields(lines[0]), strings.Fields(lines[1])
		if strings.EqualFold(a[2], b[2]) {
			return nil, false, errors.New("duplicate preset")
		}
	}
	return lines, manual, nil
}
func mayFallBackFromPreferred(ctx context.Context, wasReady, networkFailed bool) bool {
	// No fallback for cancellation, broken local executables, or a session
	// that actually became ready: never switch the user's active route.
	return ctx.Err() == nil && !wasReady && networkFailed
}
