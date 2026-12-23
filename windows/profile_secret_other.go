//go:build !windows

package main

import "errors"

func profileCrypt(_ []byte, _ bool) ([]byte, error) {
	return nil, errors.New("Хранилище подписок доступно только в Windows.")
}
