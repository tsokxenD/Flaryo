package main

import "slices"

// Explicit authorities, not corporate suffixes. Never include arbitrary
// third-party result links, Mail, Maps, YouTube, tracking or CDN hosts.
var searchDirectHosts = []string{
	"google.com", "www.google.com", "google.ru", "www.google.ru",
	"ya.ru", "www.ya.ru", "yandex.ru", "www.yandex.ru", "yandex.com", "www.yandex.com",
	"bing.com", "www.bing.com", "duckduckgo.com", "www.duckduckgo.com",
}

func (c Settings) directSites() []Rule { return c.directSitesFor(routeLocalAppData()) }
func (c Settings) discordSelected(local string) bool {
	for _, path := range c.DirectApps {
		if discordRouteFamily(path, local) != "" {
			return true
		}
	}
	return false
}

var discordDirectHosts = []string{"discord.com", "discord.gg", "discord.media", "discordapp.com", "discordapp.net"}

func (c Settings) discordPresetMatches(h, local string) bool {
	if !c.discordSelected(local) {
		return false
	}
	for _, name := range discordDirectHosts {
		if matchRule([]Rule{{Host: name, Subdomains: true}}, h) {
			return true
		}
	}
	return false
}
func (c Settings) directSitesFor(local string) []Rule {
	base := c.userDirectSites()
	if !c.discordSelected(local) {
		return base
	}
	sites := append([]Rule(nil), base...)
	for _, h := range discordDirectHosts {
		found := false
		for i, r := range sites {
			if r.Host == h {
				sites[i].Subdomains = true
				found = true
				break
			}
		}
		if !found {
			sites = append(sites, Rule{Host: h, Subdomains: true})
		}
	}
	return sites
}
func (c Settings) userDirectSites() []Rule {
	if c.SearchDirectOff {
		return c.Rules
	}
	sites := make([]Rule, 0, len(c.Rules)+len(searchDirectHosts))
	sites = append(sites, c.Rules...)
	for _, h := range searchDirectHosts {
		if !matchRule(c.Rules, h) {
			sites = append(sites, Rule{Host: h})
		}
	}
	return sites
}
func (c Settings) searchPresetMatches(h string) bool {
	return !c.SearchDirectOff && slices.Contains(searchDirectHosts, h)
}
