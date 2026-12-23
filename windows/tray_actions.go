package main

import (
	"errors"
	"strings"
	"unicode/utf16"
)

type trayActions struct {
	Show      func()
	Toggle    func()
	Connected func() bool // True both while connecting and while ready.
	Quit      func()
	Report    func(error)
}

const (
	trayActionOpen    = 101
	trayActionQuit    = 102
	trayActionConnect = 103
	trayActionStartup = 104
)

type trayActionItem struct {
	id      uintptr
	label   string
	checked bool
	enabled bool
}

func trayItems(connected, startup, startupReadable bool) []trayActionItem {
	connection := "Подключить"
	if connected {
		connection = "Отключить"
	}
	return []trayActionItem{
		{trayActionOpen, "Показать окно", false, true},
		{trayActionConnect, connection, false, true},
		{trayActionStartup, "Запускать с Windows", startup, startupReadable},
		{trayActionQuit, "Выйти", false, true},
	}
}

// This builds the single executable pathname under Run, not a shell command.
func trayStartupCommand(exe string) (string, error) {
	drive := len(exe) >= 7 && ((exe[0] >= 'A' && exe[0] <= 'Z') || (exe[0] >= 'a' && exe[0] <= 'z')) &&
		exe[1] == ':' && exe[2] == '\\'
	if !drive || !strings.HasSuffix(strings.ToLower(exe), ".exe") || strings.ContainsAny(exe, "\x00\r\n\"") {
		return "", errors.New("Для автозапуска нужен локальный путь к Emberlane.exe")
	}
	command := "\"" + exe + "\""
	if len(utf16.Encode([]rune(command))) >= 260 {
		return "", errors.New("Перенеси Emberlane в папку с более коротким путём, чтобы включить автозапуск")
	}
	return command, nil
}
