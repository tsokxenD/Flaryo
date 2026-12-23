//go:build !windows

package main

import "errors"

func openPublicRelease(u string) error {
	return errors.New("Открытие выпуска доступно в Windows.")
}
