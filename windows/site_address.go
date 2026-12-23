package main

import (
	"errors"
	"net/url"
	"strings"
)

// A pasted web address identifies a host, not a protocol/path rule. Default
// http:80 and https:443 are both representable by the Windows web proxy.
func canonicalSiteInput(raw string, ascii func(string) string) (string, error) {
	raw = strings.TrimSpace(raw)
	invalid := errors.New("Укажи домен или обычный HTTP/HTTPS-адрес без логина.")
	if raw == "" || len(raw) > 8192 || strings.ContainsAny(raw, "\r\n\t\\") {
		return "", invalid
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Host == "" || u.Opaque != "" || (u.Scheme != "http" && u.Scheme != "https") ||
		strings.HasSuffix(u.Host, ":") || (u.Port() != "" && !((u.Port() == "80" && u.Scheme == "http") || (u.Port() == "443" && u.Scheme == "https"))) {
		return "", invalid
	}
	return hostName(ascii(u.Hostname()))
}
