package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type profileAuth struct {
	port           int
	user, password string
}

func xrayPath() string {
	e, err := os.Executable()
	if err != nil {
		return ""
	}
	p := filepath.Join(filepath.Dir(e), "xray-runtime", "xray"+exeSuffix())
	a, err := os.Stat(p)
	if err != nil || !a.Mode().IsRegular() {
		return ""
	}
	return p
}
func xrayProfileConfig(s profileServer, auth profileAuth) ([]byte, error) {
	user := map[string]any{"id": s.UUID, "encryption": "none"}
	if s.Flow != "" {
		user["flow"] = s.Flow
	}
	stream := map[string]any{"network": "raw", "security": s.Security}
	switch s.Security {
	case "reality":
		cfg := map[string]any{"serverName": s.ServerName, "fingerprint": s.Fingerprint, "password": s.PublicKey, "shortId": s.ShortID}
		if s.SpiderX != "" {
			cfg["spiderX"] = s.SpiderX
		}
		if s.MLDSA65Verify != "" {
			cfg["mldsa65Verify"] = s.MLDSA65Verify
		}
		stream["realitySettings"] = cfg
	case "tls":
		cfg := map[string]any{"serverName": s.ServerName, "allowInsecure": false, "useSystemCA": true}
		if len(s.ALPN) > 0 {
			cfg["alpn"] = s.ALPN
		}
		if s.Fingerprint != "" {
			cfg["fingerprint"] = s.Fingerprint
		}
		stream["tlsSettings"] = cfg
	default:
		return nil, errors.New("Неподдерживаемая защита профиля.")
	}
	config := map[string]any{
		"log":       map[string]string{"loglevel": "none"},
		"inbounds":  []any{map[string]any{"listen": "127.0.0.1", "port": auth.port, "protocol": "socks", "settings": map[string]any{"auth": "password", "udp": false, "accounts": []any{map[string]string{"user": auth.user, "pass": auth.password}}}}},
		"outbounds": []any{map[string]any{"tag": "profile", "protocol": "vless", "settings": map[string]any{"vnext": []any{map[string]any{"address": s.Address, "port": s.Port, "users": []any{user}}}}, "streamSettings": stream}},
	}
	return json.Marshal(config)
}
func (t *torManager) startImported(s profileServer, engine string) {
	t.mu.Lock()
	if t.cancel != nil {
		t.mu.Unlock()
		return
	}
	t.gen++
	g := t.gen
	t.relay.setPort(0)
	if engine == "" {
		t.state = TorState{State: "failed", Message: "Не хватает модуля подписок. Переустанови Flaryo.", Region: "profile"}
		t.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.cancel = cancel
	t.state = TorState{State: "connecting", Message: "Запускаем сервер подписки…", Engine: true, Region: "profile"}
	t.mu.Unlock()
	go t.runImported(ctx, g, s, engine)
}
func (t *torManager) dialTransport(ctx context.Context, port int, target string) (net.Conn, error) {
	t.mu.Lock()
	auth := t.profileAuth
	profile := t.state.Region == "profile"
	t.mu.Unlock()
	if profile {
		if auth.port != port || auth.user == "" {
			return nil, errors.New("Сервер подписки не готов.")
		}
		return viaSOCKSAuth(ctx, port, target, auth.user, auth.password)
	}
	return viaSOCKS(ctx, port, target)
}
func (t *torManager) runImported(ctx context.Context, g uint64, s profileServer, engine string) {
	select {
	case t.runner <- struct{}{}:
		defer func() { <-t.runner }()
	case <-ctx.Done():
		return
	}
	fail := func(msg string) {
		if ctx.Err() == nil {
			t.update(g, "failed", msg, 0, 0, "subscription")
		}
	}
	l, e := loopback()
	if e != nil {
		fail("Не удалось подготовить локальное подключение.")
		return
	}
	username, eu := digestToken()
	password, ep := digestToken()
	auth := profileAuth{l.Addr().(*net.TCPAddr).Port, username, password}
	_ = l.Close()
	if eu != nil || ep != nil {
		fail("Не удалось подготовить локальное подключение.")
		return
	}
	if ctx.Err() != nil {
		return
	}
	// Resolve once and pin a public address; a subscription cannot make the
	// engine connect to localhost or other private machines via DNS changes.
	resolve, cancelResolve := context.WithTimeout(ctx, 4*time.Second)
	address, e := resolveProfileAddress(resolve, s.Address)
	cancelResolve()
	if e != nil {
		fail("Не удалось проверить публичный адрес сервера подписки.")
		return
	}
	s.Address = address
	content, e := xrayProfileConfig(s, auth)
	if e != nil {
		fail("Некорректный сервер подписки.")
		return
	}
	defer clear(content)
	cmd := exec.CommandContext(ctx, engine, "run", "-c", "stdin:")
	cmd.Dir = filepath.Dir(engine)
	cmd.Stdin = bytes.NewReader(content)
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	transportMemory(cmd)
	prepareChild(cmd)
	if e = cmd.Start(); e != nil {
		fail("Не удалось запустить модуль подписок.")
		return
	}
	stop := watchChild(cmd)
	defer stop()
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	defer func() { _ = cmd.Process.Kill(); <-done }()
	t.mu.Lock()
	if t.gen != g {
		t.mu.Unlock()
		return
	}
	t.profileAuth = auth
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		if t.profileAuth == auth {
			t.profileAuth = profileAuth{}
		}
		t.mu.Unlock()
	}()
	end := time.Now().Add(16 * time.Second)
	for ctx.Err() == nil && time.Now().Before(end) {
		q, cancel := context.WithTimeout(ctx, 4*time.Second)
		e = profileReady(q, auth)
		cancel()
		if e == nil {
			if !t.update(g, "ready", "Подключено.", 100, auth.port) {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-done:
				fail("Сервер подписки отключился.")
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-done:
			fail("Модуль не принял профиль сервера.")
			return
		case <-time.After(350 * time.Millisecond):
		}
	}
	fail("Не удалось подтвердить соединение с сервером подписки.")
}
func profileReady(ctx context.Context, a profileAuth) error {
	const host = "example.com"
	expected := host + ":443"
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 8192, DialContext: func(ctx context.Context, network, target string) (net.Conn, error) {
		if network != "tcp" || target != expected {
			return nil, errors.New("Неожиданная проверка.")
		}
		return viaSOCKSAuth(ctx, a.port, target, a.user, a.password)
	}}
	defer tr.CloseIdleConnections()
	c := &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	q, e := http.NewRequestWithContext(ctx, http.MethodHead, "https://"+host+"/", nil)
	if e != nil {
		return e
	}
	r, e := c.Do(q)
	if e != nil {
		return e
	}
	r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode >= 400 {
		return errors.New("Нет ответа через сервер подписки.")
	}
	return nil
}

// Registered in the NSIS installer. Has no automatic network side effects;
// the dashboard receives the supplied link only as a prefilled form field.
func profileLink(raw string) (string, error) {
	if len(raw) > 5600 {
		return "", errors.New("Ссылка импорта слишком длинная.")
	}
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "emberlane://import?") {
		return "", errors.New("Неизвестная ссылка Flaryo.")
	}
	// Decode via normal URI query semantics (including embedded HTTPS query).
	target, e := profileLinkQuery(strings.TrimPrefix(raw, "emberlane://import?"))
	if e != nil {
		return "", errors.New("Некорректная ссылка импорта.")
	}
	if _, e = profileFetchURL(target); e != nil {
		return "", e
	}
	return target, nil
}
func profileLinkQuery(raw string) (string, error) {
	q, e := url.ParseQuery(raw)
	if e != nil || len(q) != 1 || len(q["url"]) != 1 {
		return "", errors.New("invalid import URL")
	}
	return q.Get("url"), nil
}

func resolveProfileAddress(ctx context.Context, s string) (string, error) {
	if ip, e := netip.ParseAddr(s); e == nil {
		if publicIP(ip) {
			return ip.Unmap().String(), nil
		}
		return "", errors.New("Адрес сервера должен быть публичным.")
	}
	a, e := net.DefaultResolver.LookupNetIP(ctx, "ip", s)
	if e == nil {
		for _, ip := range a {
			if ip.Is4() && publicIP(ip) {
				return ip.String(), nil
			}
		}
		for _, ip := range a {
			if publicIP(ip) {
				return ip.String(), nil
			}
		}
	}
	return "", errors.New("Адрес сервера должен быть публичным.")
}
