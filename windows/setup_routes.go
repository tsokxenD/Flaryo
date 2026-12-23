package main

import (
	"errors"
	"sort"
)

// Only the user's checked extra exceptions are added. Skipping the wizard does
// not call this function. One validated config replacement updates both the relay
// and favicon allow-list afterwards. It never connects, relaunches or resets.
func (a *application) applySetupRoutes(hosts, paths []string, installed func([]string) bool) error {
	if len(hosts) > 500 || len(paths) > 300 {
		return errors.New("Слишком много исключений.")
	}
	if len(hosts)+len(paths) == 0 {
		return nil
	}
	wants := make([]Rule, 0, len(hosts))
	for _, s := range hosts {
		r, e := siteScope(s)
		if e != nil {
			return e
		}
		wants = append(wants, r)
	}
	for _, p := range paths {
		if !validRouteAppPath(p) {
			return errors.New("Некорректный путь выбранной программы.")
		}
	}
	if len(paths) > 0 && (installed == nil || !installed(paths)) {
		return errors.New("Одна из выбранных программ больше не найдена. Обнови список и попробуй снова.")
	}
	return a.edit(func(c *Settings) error {
		indices := make(map[string]int, len(c.Rules))
		for i, r := range c.Rules {
			indices[r.Host] = i
		}
		for _, want := range wants {
			if i, ok := indices[want.Host]; ok {
				if want.Subdomains {
					c.Rules[i].Subdomains = true
				}
				continue
			}
			indices[want.Host] = len(c.Rules)
			c.Rules = append(c.Rules, want)
		}
		sort.SliceStable(c.Rules, func(i, j int) bool { return c.Rules[i].Host < c.Rules[j].Host })
		existing := make(map[string]bool, len(c.DirectApps))
		local := routeLocalAppData()
		for _, p := range c.DirectApps {
			existing[routeAppKey(p, local)] = true
		}
		for _, p := range paths {
			key := routeAppKey(p, local)
			if !existing[key] {
				c.DirectApps = append(c.DirectApps, p)
				existing[key] = true
			}
		}
		return nil
	})
}
