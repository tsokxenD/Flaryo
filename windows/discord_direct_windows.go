//go:build windows

package main

import (
	"errors"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unsafe"
)

// Standard Electron direct mode for networks/clients whose WebRTC stack
// constrains itself merely because Windows has a global proxy. Normal route
// editing never kills a call, changes a shortcut or launches an application.
func launchDiscordDirect(selected string, saved []string) error {
	home := routeLocalAppData()
	channel := discordRouteFamily(selected, home)
	if channel == "" {
		return errors.New("Выбери установленный Discord в списке приложений.")
	}
	chosen := false
	for _, p := range saved {
		if discordRouteFamily(p, home) == channel {
			chosen = true
			break
		}
	}
	if !chosen {
		return errors.New("Сначала добавь этот Discord в прямые приложения.")
	}
	// Do not pass the user-supplied executable path to CreateProcess. Independently
	// resolve only the actual main executable from a known install/version.
	catalog := map[string]RouteApp{}
	arDiscordApps(catalog)
	var main string
	for _, a := range catalog {
		if ch, _, exe := discordInstall(a.Path, home); ch == channel && exe == ch+".exe" && arLocalExe(a.Path) {
			main = a.Path
			break
		}
	}
	if main == "" {
		return errors.New("Не удалось найти главный файл Discord в его папке установки.")
	}
	snap, e := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		return errors.New("Не удалось проверить, закрыт ли Discord.")
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err := windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		if !strings.EqualFold(windows.UTF16ToString(pe.ExeFile[:]), channel+".exe") {
			continue
		}
		path := arProcessPath(pe.ProcessID)
		if path == "" || discordRouteFamily(path, home) == channel {
			return errors.New("Заверши Discord через его значок в трее, затем нажми ещё раз. Текущий звонок Flaryo сам не закроет.")
		}
	}
	cmd := exec.Command(main, "--proxy-server=direct://")
	cmd.Env = discordDirectEnvironment(os.Environ())
	cmd.Dir = filepath.Dir(main)
	if err := cmd.Start(); err != nil {
		return errors.New("Не удалось открыть Discord.")
	}
	return cmd.Process.Release()
}
