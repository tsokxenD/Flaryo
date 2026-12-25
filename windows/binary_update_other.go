//go:build !windows

package main

import "errors"

func launchBinaryUpdater(string, string, string, verifiedAsset, string, string) error {
	return errors.New("Обновление только в Windows")
}
