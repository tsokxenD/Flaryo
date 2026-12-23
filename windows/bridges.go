package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const bridgesBase = "https://bridges.torproject.org/moat/circumvention/"

var fingerprint = regexp.MustCompile("^[a-fA-F0-9]{40}$")
var versionToken = regexp.MustCompile("^[0-9.]{1,24}$")
var countryPattern = regexp.MustCompile("^[a-z]{2}$")

func bridgeLine(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 1000 || strings.ContainsAny(raw, "\r\n\t\x00\"'\\") {
		return "", errors.New("Вставь одну строку с настройками моста.")
	}
	fields := strings.Fields(raw)
	if len(fields) > 0 && strings.EqualFold(fields[0], "Bridge") {
		fields = fields[1:]
	}
	if len(fields) < 4 || len(fields) > 7 || fields[0] != "webtunnel" || !fingerprint.MatchString(fields[2]) {
		return "", errors.New("Формат моста не подходит. Сверь строку с источником.")
	}
	h, p, e := net.SplitHostPort(fields[1])
	n, er := strconv.Atoi(p)
	if e != nil || er != nil || n < 1 || n > 65535 || net.ParseIP(h) == nil {
		return "", errors.New("В строке моста ошибка в адресе.")
	}
	// PT options are a key/value set, not positional fields. Some official
	// distribution responses sort these keys instead of using display order.
	seen := map[string]bool{}
	for _, opt := range fields[3:] {
		key, value, found := strings.Cut(opt, "=")
		if !found || value == "" || seen[key] {
			return "", errors.New("Некорректные параметры моста.")
		}
		seen[key] = true
		switch key {
		case "url":
			v, e := url.Parse(value)
			if e != nil || v.Scheme != "https" || v.Hostname() == "" || v.User != nil || v.Fragment != "" || strings.ContainsAny(v.Path, "\r\n\"\\") || strings.ContainsAny(value, "#") {
				return "", errors.New("Проверь HTTPS-адрес моста.")
			}
		case "ver":
			if !versionToken.MatchString(value) {
				return "", errors.New("В строке моста ошибка в версии.")
			}
		case "sni-imitation":
			// A supported WebTunnel option in current expert bundles. Pass only
			// a validated DNS name from the supplied line. lyrebird performs
			// its normal HTTPS validation; there is no insecure TLS switch.
			if _, e := hostName(value); e != nil {
				return "", errors.New("Некорректное имя в параметрах моста.")
			}
		case "addr":
			ip, e := netip.ParseAddr(value)
			if e != nil || !publicIP(ip) {
				return "", errors.New("Некорректный адрес в параметрах моста.")
			}
		default:
			return "", errors.New("В строке моста есть незнакомый параметр.")
		}
	}
	if !seen["url"] {
		return "", errors.New("В строке нет ссылки на мост.")
	}
	return strings.Join(fields, " "), nil
}

const maxBridgeBatch = 8

// Accept everything in one pasted official reply: one bridge per line and
// empty separators, not arbitrary surrounding instructions or other transports.
// A malformed line rejects the entire paste so the previous config stays valid.
func bridgeLines(raw string) ([]string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if len(raw) > maxBridgeBatch*1024 {
		return nil, errors.New("Слишком много данных. Вставь до восьми строк WebTunnel.")
	}
	lines := []string{}
	seen := map[string]bool{}
	for n, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		next, e := bridgeLine(line)
		if e != nil {
			return nil, fmt.Errorf("Строка %d: %w", n+1, e)
		}
		if seen[next] {
			continue
		}
		if len(lines) == maxBridgeBatch {
			return nil, errors.New("Можно сохранить до восьми мостов WebTunnel.")
		}
		seen[next] = true
		lines = append(lines, next)
	}
	return lines, nil
}

type bridgeFetchError struct {
	Kind, Message string
	Temporary     bool
}

func (e *bridgeFetchError) Error() string { return e.Message }

func bridgeNetError(e error) error {
	var dns *net.DNSError
	var protocol tls.RecordHeaderError
	var certificate *tls.CertificateVerificationError
	var root x509.UnknownAuthorityError
	switch {
	case errors.Is(e, context.Canceled):
		return context.Canceled
	case errors.As(e, &certificate), errors.As(e, &root), errors.As(e, &protocol):
		return &bridgeFetchError{Kind: "tls", Message: "Не удалось проверить сертификат сервиса Tor. Проверь дату Windows и сетевой фильтр. Сертификат не принят."}
	case errors.As(e, &dns):
		return &bridgeFetchError{Kind: "dns", Message: "DNS не нашёл адрес сервиса Tor. Проверь интернет или добавь официальный мост вручную.", Temporary: dns.IsTemporary || dns.IsTimeout}
	default:
		var timeout net.Error
		if errors.Is(e, context.DeadlineExceeded) || errors.As(e, &timeout) && timeout.Timeout() {
			return &bridgeFetchError{Kind: "timeout", Message: "Сервис Tor не ответил вовремя. Можно добавить официальный мост вручную.", Temporary: true}
		}
		return &bridgeFetchError{Kind: "network", Message: "Не удалось соединиться с сервисом Tor. Попробуй другую сеть или добавь официальный мост вручную.", Temporary: true}
	}
}

func bridgeJSON(data []byte) []string {
	var v any
	if json.Unmarshal(data, &v) != nil {
		return nil
	}
	result := []string{}
	seen := map[string]bool{}
	var walk func(any, int)
	walk = func(x any, depth int) {
		if depth > 9 || len(result) >= 4 {
			return
		}
		switch y := x.(type) {
		case string:
			if line, e := bridgeLine(y); e == nil && !seen[line] {
				seen[line] = true
				result = append(result, line)
			}
		case []any:
			for _, z := range y {
				walk(z, depth+1)
			}
		case map[string]any:
			for _, k := range []string{"settings", "bridges", "bridge_strings", "bridge", "webtunnel", "data", "defaults"} {
				if z, ok := y[k]; ok {
					walk(z, depth+1)
				}
			}
		}
	}
	walk(v, 0)
	return result
}

// A provider may reorder PT options or vary the dummy address in subsequent
// responses. Don't restart a second Tor process for that same actual bridge.
func newBridgeCandidates(lines, tried []string) []string {
	key := func(line string) string {
		f := strings.Fields(line)
		if len(f) < 4 {
			return line
		}
		args := append([]string(nil), f[3:]...)
		sort.Strings(args)
		return strings.ToUpper(f[2]) + " " + strings.Join(args, " ")
	}
	seen := map[string]bool{}
	for _, v := range tried {
		seen[key(v)] = true
	}
	l := []string{}
	for _, v := range lines {
		k := key(v)
		if !seen[k] {
			seen[k] = true
			l = append(l, v)
		}
	}
	return l
}

func retrieveBridges(ctx context.Context, client *http.Client, base string) ([]string, error) {
	return retrieveBridgeCandidates(ctx, client, base, false, nil)
}
func retrieveBridgeCandidates(ctx context.Context, client *http.Client, base string, defaultsOnly bool, selected func(string)) ([]string, error) {
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		defer transport.CloseIdleConnections()
		client = &http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	body := []byte(`{"transports":["webtunnel"]}`)
	const empty = "Tor не предложил WebTunnel для этой сети. Можно запросить официальный мост вручную."
	paths := []string{"settings", "defaults"}
	if defaultsOnly {
		paths = []string{"defaults"}
	}
	for _, path := range paths {
		req, e := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
		if e != nil {
			return nil, e
		}
		// Same media type used by Tor Browser's Moat client. No country override:
		// exit selection does not describe the user's network or bridge country.
		req.Header.Set("Content-Type", "application/vnd.api+json")
		req.Header.Set("Accept", "application/vnd.api+json, application/json")
		res, e := client.Do(req)
		if e != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, bridgeNetError(e)
		}
		b, e := io.ReadAll(io.LimitReader(res.Body, 131073))
		res.Body.Close()
		if e != nil || len(b) > 131072 {
			return nil, &bridgeFetchError{Kind: "response", Message: "Ответ сервиса Tor прервался или оказался слишком большим."}
		}
		code := res.StatusCode
		// Some Moat protocol errors are JSON:API error objects in a 200 response.
		var result struct {
			Errors []struct {
				Code   json.RawMessage `json:"code"`
				Status json.RawMessage `json:"status"`
			} `json:"errors"`
		}
		isJSON := json.Unmarshal(b, &result) == nil
		if code == http.StatusOK && len(result.Errors) > 0 {
			code = 400
			for _, x := range []json.RawMessage{result.Errors[0].Status, result.Errors[0].Code} {
				if n, e := strconv.Atoi(strings.Trim(string(x), "\"")); e == nil && n >= 400 && n <= 599 {
					code = n
					break
				}
			}
		}
		switch {
		case code == 429:
			return nil, &bridgeFetchError{Kind: "rate", Message: "Tor временно ограничил запросы. Попробуй позже или добавь официальный мост вручную."}
		case code == 401 || code == 403 || strings.Contains(strings.ToLower(string(b)), "captcha"):
			return nil, &bridgeFetchError{Kind: "denied", Message: "Автоматическая выдача недоступна или требует подтверждения. Можно запросить мост у Tor вручную."}
		case code == 406 && path == "settings":
			continue
		case code != 200:
			return nil, &bridgeFetchError{Kind: "server", Message: fmt.Sprintf("Сервис Tor ответил HTTP %d. Можно добавить официальный мост вручную.", code), Temporary: code == 500 || code == 502 || code == 503 || code == 504}
		case !isJSON:
			return nil, &bridgeFetchError{Kind: "response", Message: "Сервис вернул не настройки моста. Проверь, не нужно ли войти в эту сеть."}
		}
		if out := bridgeJSON(b); len(out) > 0 {
			if selected != nil {
				selected(path)
			}
			return out, nil
		}
	}
	return nil, &bridgeFetchError{Kind: "empty", Message: empty}
}

// Retries only plausible temporary operational errors. No retry after a refusal,
// CAPTCHA, rate limit, certificate error, or when no WebTunnel was offered.
func discoverBridges(ctx context.Context, fetch func(context.Context) ([]string, error)) ([]string, error) {
	var lines []string
	var e error
	for i := 0; i < 2; i++ {
		attempt, cancel := context.WithTimeout(ctx, 9*time.Second)
		lines, e = fetch(attempt)
		inner := attempt.Err()
		cancel()
		if e == nil {
			return lines, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(inner, context.DeadlineExceeded) {
			e = bridgeNetError(inner)
		}
		var f *bridgeFetchError
		if !errors.As(e, &f) || !f.Temporary || i == 1 {
			return nil, e
		}
		timer := time.NewTimer(450 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
	return lines, e
}

// Persist only a batch that established a Tor circuit. Never emit private bridge
// lines or URLs into logs, diagnostics, notifications or responses to the UI.
const bridgeLifetime = 7 * 24 * time.Hour

type bridgeCache struct {
	At      time.Time `json:"verified"`
	Bridges []string  `json:"bridges"`
}

func cachedBridges(root string, now time.Time) []string {
	return cachedBridgesFor(root, now, bridgeLifetime)
}

func cachedBridgesFor(root string, now time.Time, maxAge time.Duration) []string {
	f, e := os.Open(filepath.Join(root, "webtunnel-cache.json"))
	if e != nil {
		return nil
	}
	defer f.Close()
	raw, e := io.ReadAll(io.LimitReader(f, 8193))
	if e != nil || len(raw) > 8192 {
		return nil
	}
	var c bridgeCache
	if json.Unmarshal(raw, &c) != nil || c.At.After(now.Add(5*time.Minute)) || now.Sub(c.At) > maxAge || len(c.Bridges) > 4 {
		return nil
	}
	var good []string
	for _, s := range c.Bridges {
		if v, e := bridgeLine(s); e == nil {
			good = append(good, v)
		}
	}
	return good
}
func saveBridgeCache(root string, now time.Time, batch []string) {
	var batchOK []string
	for _, s := range batch {
		if v, e := bridgeLine(s); e == nil && len(batchOK) < 4 {
			batchOK = append(batchOK, v)
		}
	}
	if len(batchOK) == 0 {
		return
	}
	raw, e := json.Marshal(bridgeCache{now, batchOK})
	if e != nil {
		return
	}
	f, e := os.CreateTemp(root, ".webtunnel-")
	if e != nil {
		return
	}
	name := f.Name()
	defer os.Remove(name)
	_, ew := f.Write(raw)
	ec := f.Close()
	if ew == nil && ec == nil {
		_ = os.Rename(name, filepath.Join(root, "webtunnel-cache.json"))
	}
}
