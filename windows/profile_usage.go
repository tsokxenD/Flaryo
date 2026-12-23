package main

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

type profileUsage struct {
	Used      *int64 `json:"used,omitempty"`
	Limit     *int64 `json:"limit,omitempty"`
	Expires   *int64 `json:"expires,omitempty"`
	CheckedAt int64  `json:"checkedAt"`
}

func subscriptionUsage(header string, body []byte, now time.Time) *profileUsage {
	header = strings.TrimSpace(header)
	if header == "" {
		b := bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(body), []byte{0xef, 0xbb, 0xbf}))
		if len(b) > 0 && b[0] != '#' && b[0] != '{' && b[0] != '[' && !bytes.Contains(b, []byte("://")) {
			b = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(profileB64(string(b))), []byte{0xef, 0xbb, 0xbf}))
		}
		for i, row := range bytes.Split(b, []byte{'\n'}) {
			if i >= 4096 {
				break
			}
			row = bytes.TrimSpace(row)
			const key = "#subscription-userinfo:"
			if len(row) >= len(key) && strings.EqualFold(string(row[:len(key)]), key) {
				header = strings.TrimSpace(string(row[len(key):]))
				break
			}
		}
	}
	if header == "" || len(header) > 1024 {
		return nil
	}
	seen := map[string]bool{}
	fields := map[string]int64{}
	const maxPrecise = 1<<53 - 1
	for _, item := range strings.Split(header, ";") {
		key, val, ok := strings.Cut(item, "=")
		key = strings.ToLower(strings.TrimSpace(key))
		if !ok || seen[key] {
			if seen[key] {
				delete(fields, key)
			}
			continue
		}
		seen[key] = true
		switch key {
		case "upload", "download", "total", "expire":
		default:
			continue
		}
		n, e := strconv.ParseInt(strings.TrimSpace(val), 10, 64)
		if e == nil && n >= 0 && n <= maxPrecise {
			fields[key] = n
		}
	}
	u := &profileUsage{CheckedAt: now.UnixMilli()}
	up, upOK := fields["upload"]
	down, downOK := fields["download"]
	if upOK && downOK && up <= maxPrecise-down {
		n := up + down
		u.Used = &n
	}
	if n := fields["total"]; n > 0 {
		u.Limit = &n
	} // Zero in these formats does not specify a positive quota.
	if n := fields["expire"]; n > 0 {
		if n > 32000000000 {
			n /= 1000
		}
		if n > 0 && n <= 253402300799 {
			u.Expires = &n
		}
	}
	if u.Used == nil && u.Limit == nil && u.Expires == nil {
		return nil
	}
	return u
}
