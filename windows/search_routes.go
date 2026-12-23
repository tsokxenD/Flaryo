package main

import "slices"

// Explicit authorities, not corporate suffixes. Never include arbitrary
// third-party result links, Mail, Maps, YouTube, tracking or CDN hosts.
var searchDirectHosts = []string{
	"google.com", "www.google.com", "google.ru", "www.google.ru",
	"ya.ru", "www.ya.ru", "yandex.ru", "www.yandex.ru", "yandex.com", "www.yandex.com",
	"bing.com", "www.bing.com", "duckduckgo.com", "www.duckduckgo.com",
}

func (c Settings) directSites() []Rule {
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
