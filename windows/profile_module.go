package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const officialModuleURL = "https://github.com/XTLS/Xray-core/releases/download/v26.11.9/Xray-windows-64.zip"
const officialModuleSHA = "1262522266337b824f07beb8e1375786b437683b3890105469088f8e17e0a69d"
const moduleMaxBytes = 19 * 1024 * 1024

var moduleMu sync.Mutex

func allowedModuleURL(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	if strings.EqualFold(u.Hostname(), "github.com") {
		return u.String() == officialModuleURL
	}
	return strings.EqualFold(u.Hostname(), "release-assets.githubusercontent.com") || strings.EqualFold(u.Hostname(), "objects.githubusercontent.com")
}
func downloadModule(ctx context.Context) ([]byte, error) {
	t := &http.Transport{TLSHandshakeTimeout: 10 * time.Second, MaxResponseHeaderBytes: 32768, DisableKeepAlives: true}
	defer t.CloseIdleConnections()
	c := &http.Client{Transport: t, Timeout: 120 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 || !allowedModuleURL(req.URL) {
			return http.ErrUseLastResponse
		}
		req.Header.Del("Referer")
		return nil
	}}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, officialModuleURL, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "Emberlane module installer")
	res, e := c.Do(req)
	if e != nil {
		return nil, errors.New("Не получилось скачать модуль с GitHub. Проверь соединение и повтори.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New("GitHub не выдал архив модуля. Попробуй ещё раз.")
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, moduleMaxBytes+1))
	if e != nil || len(b) > moduleMaxBytes {
		return nil, errors.New("Архив модуля загружен не полностью или превышает лимит.")
	}
	return b, nil
}
func modulePayload(b []byte, expected string) (exe, license []byte, e error) {
	bad := errors.New("Подлинность загруженного модуля не подтверждена.")
	sum := sha256.Sum256(b)
	if len(b) == 0 || len(b) > moduleMaxBytes || hex.EncodeToString(sum[:]) != expected {
		return nil, nil, bad
	}
	arc, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return nil, nil, bad
	}
	for _, z := range arc.File {
		var target *[]byte
		var limit int64
		switch z.Name {
		case "xray.exe":
			target = &exe
			limit = 48 * 1024 * 1024
		case "LICENSE":
			target = &license
			limit = 64 * 1024
		default:
			continue
		}
		if *target != nil || !z.Mode().IsRegular() || z.UncompressedSize64 > uint64(limit) {
			return nil, nil, bad
		}
		f, e := z.Open()
		if e != nil {
			return nil, nil, bad
		}
		contents, e := io.ReadAll(io.LimitReader(f, limit+1))
		_ = f.Close()
		if e != nil || len(contents) == 0 || int64(len(contents)) > limit {
			return nil, nil, bad
		}
		*target = contents
	}
	if len(exe) < 4 || string(exe[:2]) != "MZ" || len(license) == 0 {
		return nil, nil, bad
	}
	return exe, license, nil
}
func writeModuleFile(dir, name string, b []byte) error {
	f, e := os.CreateTemp(dir, "module-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return atomicSettingsReplace(f.Name(), filepath.Join(dir, name))
}
func installOfficialModule(ctx context.Context) error {
	if !moduleMu.TryLock() {
		return errors.New("Модуль уже загружается.")
	}
	defer moduleMu.Unlock()
	if xrayPath() != "" {
		return nil
	}
	executable, e := os.Executable()
	if e != nil {
		return errors.New("Не найдена папка Emberlane.")
	}
	target := filepath.Join(filepath.Dir(executable), "xray-runtime")
	b, e := downloadModule(ctx)
	if e != nil {
		return e
	}
	mod, license, e := modulePayload(b, officialModuleSHA)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(target, 0700); e != nil {
		return errors.New("Не удалось записать модуль. Проверь папку установки.")
	}
	if d, e := os.Lstat(target); e != nil || !d.IsDir() || d.Mode()&os.ModeSymlink != 0 {
		return errors.New("Недоступная папка установки.")
	}
	notice := []byte("Xray-core v26.11.9 (unmodified). MPL-2.0. Source: https://github.com/XTLS/Xray-core/tree/v26.11.9\r\n")
	if writeModuleFile(target, "LICENSE", license) != nil || writeModuleFile(target, "SOURCE.txt", notice) != nil || writeModuleFile(target, "xray.exe", mod) != nil {
		return errors.New("Не удалось записать модуль. Проверь папку установки.")
	}
	return nil
}
