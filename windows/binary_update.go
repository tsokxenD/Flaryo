package main

import (
	"context"
	"emberlane.local/windows/internal/updatebundle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

func updateAssetName(tag string) string {
	return "Flaryo-" + strings.TrimPrefix(tag, "v") + "-Windows-Update.zip"
}

type verifiedAsset struct {
	Tag, URL, Digest string
	Size             int64
}

func verifiedBinaryAsset(r publicRelease, tag string) (verifiedAsset, bool) {
	if r.Draft || r.Pre || r.Tag != tag || !strings.HasPrefix(tag, "v") || !stableReleasePattern.MatchString(tag) {
		return verifiedAsset{}, false
	}
	name := updateAssetName(tag)
	target := "https://github.com/" + updateRepository + "/releases/download/" + tag + "/" + name
	var v verifiedAsset
	seen := 0
	for _, a := range r.Assets {
		if a.Name == name {
			seen++
			d, ok := strings.CutPrefix(a.Digest, "sha256:")
			if ok && updatebundle.ValidDigest(d) && a.State == "uploaded" && a.Size > 0 && a.Size <= updatebundle.MaxArchive && a.URL == target {
				v = verifiedAsset{Tag: tag, URL: target, Digest: d, Size: a.Size}
			}
		}
	}
	return v, seen == 1 && v.Digest != ""
}
func updateDownloadHost(host string) bool {
	return host == "github.com" || host == "release-assets.githubusercontent.com" || host == "objects.githubusercontent.com"
}
func updateDownloadURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.User == nil && u.Fragment == "" && u.Port() == "" && updateDownloadHost(u.Hostname()) && u.Opaque == ""
}
func updateRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 4 || !updateDownloadURL(req.URL) || req.URL.Hostname() == "github.com" {
		return errors.New("Неожиданный адрес загрузки GitHub")
	}
	return nil
}

type binaryState struct {
	State   string `json:"state"`
	Bytes   int64  `json:"bytes"`
	Total   int64  `json:"total"`
	Message string `json:"message,omitempty"`
}
type binaryUpdater struct {
	mu        sync.Mutex
	wg        sync.WaitGroup
	viewState binaryState
	cancel    context.CancelFunc
	closed    bool
}

func (b *binaryUpdater) view() binaryState { b.mu.Lock(); defer b.mu.Unlock(); return b.viewState }
func (b *binaryUpdater) set(s binaryState) { b.mu.Lock(); defer b.mu.Unlock(); b.viewState = s }
func (b *binaryUpdater) stop() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.viewState.State == "restarting" {
		return errors.New("Уже применяем обновление")
	}
	if b.cancel != nil {
		b.cancel()
	}
	return nil
}
func (b *binaryUpdater) close() {
	b.mu.Lock()
	b.closed = true
	if b.cancel != nil && b.viewState.State != "restarting" {
		b.cancel()
	}
	b.mu.Unlock()
	b.wg.Wait()
}
func downloadVerified(ctx context.Context, cl *http.Client, asset verifiedAsset, path string, progress func(int64)) error {
	u, e := url.Parse(asset.URL)
	if e != nil || !updateDownloadURL(u) {
		return errors.New("Недопустимый адрес обновления")
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if e != nil {
		return e
	}
	req.Header.Set("Accept", "application/zip")
	req.Header.Set("User-Agent", "Flaryo-Windows/"+version)
	resp, e := cl.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength >= 0 && resp.ContentLength != asset.Size {
		return errors.New("GitHub вернул неожиданный размер или ответ")
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	var done int64
	buf := make([]byte, 128*1024)
	for {
		n, er := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > asset.Size {
				return errors.New("Размер архива больше опубликованного")
			}
			if _, e = f.Write(buf[:n]); e != nil {
				return e
			}
			progress(done)
		}
		if er == io.EOF {
			break
		}
		if er != nil {
			return er
		}
	}
	if done != asset.Size {
		return errors.New("Загрузка обновления неполная")
	}
	return f.Sync()
}
func (a *application) startBinaryUpdate(expected string) error {
	if runtime.GOOS != "windows" || a.updates == nil {
		return errors.New("Встроенное обновление доступно только в Windows")
	}
	v := a.updates.view()
	if v.State != "available" || !v.Installable || v.Latest != expected || !newerRelease(expected, version) {
		return errors.New("Сначала проверь доступность обновления")
	}
	b := &a.binaryUpdate
	b.mu.Lock()
	if b.closed || b.cancel != nil {
		b.mu.Unlock()
		return errors.New("Обновление уже выполняется")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	b.cancel = cancel
	b.viewState = binaryState{State: "checking"}
	b.wg.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.wg.Done()
		defer cancel()
		e := a.installBinaryUpdate(ctx, expected)
		b.mu.Lock()
		defer b.mu.Unlock()
		b.cancel = nil
		if e != nil {
			if errors.Is(e, context.Canceled) {
				b.viewState = binaryState{State: "cancelled", Message: "Обновление отменено. Установленная версия не изменена."}
			} else {
				b.viewState = binaryState{State: "error", Message: e.Error()}
			}
		}
	}()
	return nil
}
func (a *application) installBinaryUpdate(ctx context.Context, expected string) error {
	b := &a.binaryUpdate
	cur, e := os.Executable()
	if e != nil {
		return e
	}
	dir, e := updatebundle.CanonicalDir(filepath.Dir(cur))
	if e != nil || !strings.EqualFold(filepath.Base(cur), "Emberlane.exe") {
		return errors.New("Не удалось подтвердить папку Flaryo")
	}
	helper := filepath.Join(dir, "Flaryo-Updater.exe")
	if !updatebundle.Regular(cur) || !updatebundle.Regular(helper) {
		return errors.New("Модуль встроенного обновления не найден. Скачай новый выпуск вручную")
	}
	// Validating and downloading do not modify installed files; stage is a new
	// random same-volume directory. The user's ordinary configuration is untouched.
	stage, e := os.MkdirTemp(dir, ".flaryo-update-")
	if e != nil {
		return errors.New("Нет доступа для записи в папку Flaryo. Обновление не установлено")
	}
	keep := false
	defer func() {
		if !keep {
			for _, n := range []string{"archive.zip", "runner.exe"} {
				_ = os.Remove(filepath.Join(stage, n))
			}
			_ = os.Remove(stage)
		}
	}()
	active := a.ownership.owns()
	port := a.readyUpdatePort()
	if active && port == 0 || !active && a.desired.Load() {
		return errors.New("Дождись готовности подключения или отключи прокси")
	}
	routeOkay := func() bool {
		if active {
			return a.readyUpdatePort() == port
		}
		return !a.desired.Load() && !a.ownership.owns()
	}
	if !routeOkay() {
		return errors.New("Маршрут изменился. Повтори обновление")
	}
	// Restage against fresh authenticated GitHub metadata, not a browser link,
	// cached JSON, remote checksum read from the downloaded ZIP or user settings.
	metadata, e := a.fetchReleaseMode(ctx, latestEndpoint(updateRepository), active)
	if e != nil {
		return errors.New("Не удалось подтвердить выпуск на GitHub")
	}
	asset, ok := verifiedBinaryAsset(metadata, "v"+expected)
	if !ok {
		return errors.New("GitHub не предоставил подтверждённый архив и SHA-256. Открой официальный выпуск вручную")
	}
	d := net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{TLSHandshakeTimeout: 15 * time.Second, ResponseHeaderTimeout: 25 * time.Second, MaxResponseHeaderBytes: 16384, DisableKeepAlives: true, DialContext: func(c context.Context, network, addr string) (net.Conn, error) {
		h, p, e := net.SplitHostPort(addr)
		if e != nil || p != "443" || network != "tcp" || !updateDownloadHost(h) || !routeOkay() {
			return nil, errors.New("Маршрут загрузки недоступен")
		}
		if active {
			return a.tor.dialTransport(c, port, addr)
		}
		return d.DialContext(c, network, addr)
	}}
	defer tr.CloseIdleConnections()
	// Abort during a network transition instead of silently switching routes.
	dlctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		tick := time.NewTicker(350 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-dlctx.Done():
				return
			case <-tick.C:
				if !routeOkay() {
					cancel()
					return
				}
			}
		}
	}()
	b.set(binaryState{State: "downloading", Total: asset.Size})
	archive := filepath.Join(stage, "archive.zip")
	cl := &http.Client{Transport: tr, CheckRedirect: updateRedirect}
	if e = downloadVerified(dlctx, cl, asset, archive, func(n int64) { b.set(binaryState{State: "downloading", Bytes: n, Total: asset.Size}) }); e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !routeOkay() {
			return errors.New("Маршрут изменился. Повтори загрузку")
		}
		return errors.New("Не удалось скачать обновление полностью")
	}
	b.set(binaryState{State: "verifying", Bytes: asset.Size, Total: asset.Size})
	if _, e = updatebundle.Verify(archive, asset.Digest, asset.Size, expected); e != nil {
		return e
	}
	old, e := updatebundle.DigestFile(cur)
	if e != nil {
		return e
	}
	helperBytes, e := os.ReadFile(helper)
	if e != nil || len(helperBytes) > updatebundle.MaxBinary {
		return errors.New("Модуль обновления повреждён")
	}
	if e = updatebundle.WriteExclusive(filepath.Join(stage, "runner.exe"), helperBytes); e != nil {
		return e
	}
	// Point of no return: update was explicitly confirmed, all bytes verified and
	// staged, never replace while the old process is still running.
	b.mu.Lock()
	if ctx.Err() != nil {
		b.mu.Unlock()
		return ctx.Err()
	}
	if !routeOkay() {
		b.mu.Unlock()
		return errors.New("Маршрут изменился")
	}
	b.viewState = binaryState{State: "restarting", Bytes: asset.Size, Total: asset.Size}
	b.mu.Unlock()
	cancel()
	was := a.ownership.owns()
	resumeMode := "off"
	if was {
		resumeMode = "builtin"
		if a.tor.snapshot().Region == "profile" {
			resumeMode = "profile"
		}
	}
	if e = a.disconnect(); e != nil {
		return fmt.Errorf("Не удалось безопасно отключить прокси: %w", e)
	}
	if e = launchBinaryUpdater(filepath.Join(stage, "runner.exe"), a.data, expected, asset, old, resumeMode); e != nil {
		if resumeMode == "builtin" {
			a.connectBuiltin()
		} else if resumeMode == "profile" {
			a.connect()
		}
		return fmt.Errorf("Не удалось подтвердить модуль обновления; файлы не заменены: %w", e)
	}
	keep = true
	a.quit()
	return nil
}

func markBinaryUpdateHealthy(exe, base string) error {
	if filepath.Base(base) != base || !strings.HasPrefix(base, ".flaryo-update-") || len(base) > 80 {
		return errors.New("Некорректная папка проверки обновления")
	}
	dir, e := updatebundle.CanonicalDir(filepath.Dir(exe))
	if e != nil {
		return e
	}
	stage, e := updatebundle.CanonicalDir(filepath.Join(dir, base))
	if e != nil || !strings.EqualFold(filepath.Dir(stage), dir) {
		return errors.New("Не удалось подтвердить готовность обновления")
	}
	return updatebundle.WriteExclusive(filepath.Join(stage, "core-ready"), []byte(version))
}
