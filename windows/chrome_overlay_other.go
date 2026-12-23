//go:build !windows || !amd64

package main

func startChromeOverlay(enabled func() bool, isDirect func(string) bool, toggle func(string) (bool, error)) func() {
	return func() {}
}
