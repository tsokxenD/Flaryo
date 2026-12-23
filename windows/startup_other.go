//go:build !windows

package main

import "errors"

func startupEnabled() (bool, error) {
	return false, errors.New("Автозапуск доступен только в Windows")
}
func setStartup(bool) error {
	return errors.New("Автозапуск доступен только в Windows")
}
