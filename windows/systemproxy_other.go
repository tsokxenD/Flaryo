//go:build !windows

package main

import "errors"

func readSystemProxy() (systemProxyConfig, error) {
	return systemProxyConfig{}, errors.New("Системный прокси доступен только в Windows.")
}
func writeSystemProxy(systemProxyConfig) error {
	return errors.New("Системный прокси доступен только в Windows.")
}
