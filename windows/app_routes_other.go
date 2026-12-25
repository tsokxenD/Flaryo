//go:build !windows

package main

import "errors"

func routeLocalAppData() string { return "" }

func applicationDirect(remote, local string, exempt []string) bool { return false }
func listRouteApps(offset, limit int, saved []string, query string, _ bool) RouteAppPage {
	return appPagedQuery(nil, saved, routeLocalAppData(), query, offset, limit)
}
func pickRouteApp() (RouteApp, error) {
	return RouteApp{}, errors.New("Выбор .exe доступен только в Windows.")
}

func discordApplicationDirect(remote, local string, exempt []string) bool { return false }

func checkSetupApps(paths []string) bool { return len(paths) == 0 }

func launchDiscordDirect(string, []string) error {
	return errors.New("Запуск Discord доступен только в Windows.")
}
