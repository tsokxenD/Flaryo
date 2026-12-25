package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web/*
var assets embed.FS

const version = "1.0.2"

type Settings struct {
	SearchDirectOff  bool     `json:"searchDirectOff,omitempty"`
	SiteIconAutoOff  bool     `json:"siteIconAutoOff,omitempty"`
	UIRevision       int      `json:"uiRevision,omitempty"`
	Theme            string   `json:"theme,omitempty"`
	ReduceMotion     bool     `json:"reduceMotion,omitempty"`
	WelcomeDone      bool     `json:"welcomeDone"`
	BrowserButtonOff bool     `json:"browserButtonOff,omitempty"`
	Schema           int      `json:"schema,omitempty"`
	Rules            []Rule   `json:"rules"`
	DirectApps       []string `json:"directApps"`
	Region           string   `json:"region"`
	Bridge           string   `json:"bridge,omitempty"`
	ProfileID        string   `json:"selectedProfile,omitempty"`
}
type application struct {
	data, origin, prefix, proxyAddr string
	cfg                             Settings
	mu                              sync.Mutex
	conn                            sync.Mutex
	desired                         atomic.Bool
	tor                             *torManager
	router                          *relay
	ownership                       *proxyOwnership
	window                          dashboardWindow
	quit                            func()
	proxyError                      string
	wakeProxy                       chan struct{}
	metrics                         *routeMetrics
	regionScan                      regionScanner
	updates                         *releaseChecker
	binaryUpdate                    binaryUpdater
	icons                           *siteIcons
	profiles                        *profileBook
}

func configDefaults() Settings {
	return Settings{UIRevision: 1, Theme: "system", Schema: 2, Rules: []Rule{}, DirectApps: []string{}, Region: "auto"}
}
func validConfig(c Settings) (Settings, error) {
	if c.ProfileID != "" {
		if v, e := hex.DecodeString(c.ProfileID); e != nil || len(v) != 24 {
			return c, errors.New("Некорректный профиль подписки.")
		}
	}
	if c.Region != "auto" && !countryPattern.MatchString(c.Region) {
		return c, errors.New("Выбери подходящий регион.")
	}
	if len(c.Rules) > 500 || len(c.DirectApps) > 300 {
		return c, errors.New("Достигнут предел списка исключений.")
	}
	if c.Rules == nil {
		c.Rules = []Rule{}
	}
	if c.DirectApps == nil {
		c.DirectApps = []string{}
	}
	hset := map[string]bool{}
	for i, r := range c.Rules {
		h, e := normalizeRule(r.Host)
		if e != nil {
			return c, e
		}
		if hset[h] {
			return c, errors.New("Такой сайт уже есть.")
		}
		hset[h] = true
		c.Rules[i] = Rule{Host: h, Subdomains: r.Subdomains}
	}
	for _, s := range c.DirectApps {
		if !validRouteAppPath(s) {
			return c, errors.New("Некорректный путь приложения.")
		}
	}
	c.DirectApps = mergeProductRules(c.DirectApps, routeLocalAppData())
	if c.Bridge != "" {
		lines, e := bridgeLines(c.Bridge)
		if e != nil {
			return c, e
		}
		c.Bridge = strings.Join(lines, "\n")
	}
	return c, nil
}
func loadSettings(root string) (Settings, error) {
	c := configDefaults()
	b, e := os.ReadFile(filepath.Join(root, "settings.json"))
	if errors.Is(e, os.ErrNotExist) {
		return c, nil
	}
	if e != nil || len(b) > 200000 {
		return c, errors.New("Не удалось прочитать настройки Flaryo.")
	}
	c.Schema = 0
	c.UIRevision = 0
	if json.Unmarshal(b, &c) != nil {
		return c, errors.New("Настройки Flaryo повреждены.")
	}
	if c.Schema < 2 {
		// Old rules meant the opposite: they were Tor inclusions. They must never become direct exclusions silently.
		c.Rules = []Rule{}
		c.DirectApps = []string{}
		c.Schema = 2
	}
	if c.UIRevision == 0 {
		c.WelcomeDone = true
		c.UIRevision = 1
	}
	if !appearanceValid(c.Theme) {
		c.Theme = "system"
	}
	if !supported123Region(c.Region) {
		c.Region = "auto"
	}
	return validConfig(c)
}
func saveSettings(root string, c Settings) error {
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(root, "settings-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return atomicSettingsReplace(f.Name(), filepath.Join(root, "settings.json"))
}
func normalizeRule(raw string) (string, error) { return canonicalSiteInput(raw, siteInputASCII) }
func (a *application) config() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return copyConfig(a.cfg)
}
func copyConfig(c Settings) Settings {
	c.Rules = append([]Rule{}, c.Rules...)
	c.DirectApps = append([]string{}, c.DirectApps...)
	return c
}
func (a *application) edit(f func(*Settings) error) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := copyConfig(a.cfg)
	if e := f(&c); e != nil {
		return e
	}
	c, e := validConfig(c)
	if e != nil {
		return e
	}
	if a.ownership != nil {
		if e = a.ownership.setSites(c.directSites()); e != nil {
			return e
		}
	}
	if e = saveSettings(a.data, c); e != nil {
		if a.ownership != nil {
			if re := a.ownership.setSites(a.cfg.directSites()); re != nil {
				return re
			}
		}
		return errors.New("Не удалось сохранить правила.")
	}
	a.cfg = c
	a.router.setExclusions(c.directSites(), c.DirectApps)
	if c.SiteIconAutoOff {
		a.icons.cancelAutomatic()
	}
	a.icons.syncRules(c.Rules, !c.SiteIconAutoOff)
	return nil
}
func (a *application) isDirect(h string) bool {
	h, e := normalizeRule(h)
	if e != nil {
		return false
	}
	c := a.config()
	return matchRule(c.directSites(), h)
}
func (a *application) toggleSite(h string) (bool, error) {
	h, e := normalizeRule(h)
	if e != nil {
		return false, e
	}
	direct := false
	e = a.edit(func(c *Settings) error {
		if c.discordPresetMatches(h, routeLocalAppData()) {
			return errors.New("На адрес действует правило приложения Discord. Чтобы убрать автоматический обход, верни Discord под прокси в маршрутах.")
		}
		if c.searchPresetMatches(h) {
			return errors.New("Сайт входит в группу «Поисковые системы напрямую». Её можно отключить в маршрутах.")
		}
		for _, r := range c.Rules {
			if r.Subdomains && (h == r.Host || strings.HasSuffix(h, "."+r.Host)) {
				return errors.New("Действует правило для родительского домена. Измени его в маршрутах.")
			}
		}
		for i, r := range c.Rules {
			if r.Host == h {
				c.Rules = append(c.Rules[:i], c.Rules[i+1:]...)
				return nil
			}
		}
		direct = true
		c.Rules = append(c.Rules, Rule{Host: h})
		sort.Slice(c.Rules, func(i, j int) bool { return c.Rules[i].Host < c.Rules[j].Host })
		return nil
	})
	return direct && e == nil, e
}
func (a *application) toggleApp(p string) error {
	if !validRouteAppPath(p) {
		return errors.New("Выбери локальный исполняемый файл приложения.")
	}
	return a.edit(func(c *Settings) error {
		previous := c.DirectApps
		retained := previous[:0]
		for _, path := range previous {
			if !sameRouteApp(path, p) {
				retained = append(retained, path)
			}
		}
		if len(retained) == len(previous) {
			retained = append(retained, p)
		}
		c.DirectApps = retained
		return nil
	})
}
func (a *application) connect()        { a.connectUsing(false) }
func (a *application) connectBuiltin() { a.connectUsing(true) }
func (a *application) connectUsing(builtin bool) {
	a.conn.Lock()
	defer a.conn.Unlock()
	if builtin && (a.tor.inUse() || a.ownership.owns()) {
		return
	}
	a.updates.stopRequest()
	a.proxyError = ""
	a.desired.Store(true)
	cfg := a.config()
	if builtin {
		cfg.ProfileID = ""
	} // ephemeral choice; preserve inactive subscription data.
	if cfg.ProfileID != "" {
		server, ok := a.profiles.get(cfg.ProfileID)
		if !ok {
			a.desired.Store(false)
			a.proxyError = "Подписка больше не доступна. Выбери другое подключение."
			a.requestProxyCheck()
			return
		}
		a.tor.startImported(server, xrayPath())
	} else {
		a.tor.start(cfg)
	}
	a.requestProxyCheck()
}
func (a *application) disconnect() error {
	a.conn.Lock()
	defer a.conn.Unlock()
	a.updates.stopRequest()
	a.desired.Store(false)
	e := a.ownership.deactivate()
	if e != nil {
		a.proxyError = e.Error()
	} else {
		a.proxyError = ""
	}
	a.tor.stop()
	if a.metrics != nil {
		a.metrics.setConnected(false, "", 0)
	}
	a.requestProxyCheck()
	return e
}
func (a *application) editProfileChoice(req action) error {
	a.conn.Lock()
	defer a.conn.Unlock()
	if a.tor.inUse() || a.ownership.owns() {
		return errors.New("Сначала отключи прокси.")
	}
	id := a.config().ProfileID
	if req.Op == "profileDelete" {
		if id == req.ProfileID {
			if e := a.edit(func(c *Settings) error { c.ProfileID = ""; return nil }); e != nil {
				return e
			}
		}
		return a.profiles.edit(req.ProfileID, "", true)
	}
	if req.ProfileID != "" {
		if xrayPath() == "" {
			return errors.New("Не хватает модуля подписок.")
		}
		if e := a.profiles.edit(req.ProfileID, req.ServerID, false); e != nil {
			return e
		}
	}
	return a.edit(func(c *Settings) error { c.ProfileID = req.ProfileID; return nil })
}

func (a *application) requestProxyCheck() {
	select {
	case a.wakeProxy <- struct{}{}:
	default:
	}
}
func (a *application) proxyCheckDelay() time.Duration {
	if runtime.GOOS != "windows" {
		return 0
	}
	if a.ownership.owns() {
		return 2500 * time.Millisecond
	}
	if !a.desired.Load() {
		return 0
	}
	state := a.tor.snapshot().State
	if state == "bridge" || state == "connecting" {
		return 250 * time.Millisecond
	}
	// The network may become ready between the previous check and this read.
	if state == "ready" {
		a.conn.Lock()
		blocked := a.proxyError != ""
		a.conn.Unlock()
		if !blocked {
			return 100 * time.Millisecond
		}
	}
	return 0
}
func (a *application) refreshProxy(check bool) {
	a.conn.Lock()
	defer a.conn.Unlock()
	defer a.syncRouteMetrics()
	if !a.desired.Load() || runtime.GOOS != "windows" {
		return
	}
	if a.ownership.owns() {
		if check {
			a.ownership.inspect()
		}
		return
	}
	if a.proxyError != "" || a.tor.snapshot().State != "ready" {
		return
	}
	if e := a.ownership.activate(a.proxyAddr); e != nil {
		a.proxyError = e.Error()
	}
}
func (a *application) syncRouteMetrics() {
	if a.metrics == nil {
		return
	}
	s := a.tor.snapshot()
	noteTrayConnectionState(trayVisualState(a.desired.Load(), a.ownership.owns(), s.State))
	a.router.mu.Lock()
	port := a.router.port
	a.router.mu.Unlock()
	a.metrics.setConnected(a.desired.Load() && a.ownership.owns() && s.State == "ready" && port != 0 && s.Region != "profile", s.Region, port)
}
func (a *application) dashboard() string { return a.origin + a.prefix }

type action struct {
	Hosts        []string `json:"hosts"`
	Paths        []string `json:"paths"`
	Theme        string   `json:"theme"`
	ReduceMotion *bool    `json:"reduceMotion"`
	Enabled      *bool    `json:"enabled"`
	Op           string   `json:"op"`
	Host         string   `json:"host"`
	Path         string   `json:"path"`
	Region       string   `json:"region"`
	Bridge       string   `json:"bridge"`
	ProfileURL   string   `json:"profileURL"`
	PreviewID    string   `json:"previewID"`
	ProfileName  string   `json:"profileName"`
	ProfileID    string   `json:"profileID"`
	ServerID     string   `json:"serverID"`
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func (a *application) serve(w http.ResponseWriter, r *http.Request) {
	if r.Host != strings.TrimPrefix(a.origin, "http://") || !strings.HasPrefix(r.URL.Path, a.prefix) || r.URL.RawPath != "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'none'")
	part := strings.TrimPrefix(r.URL.Path, a.prefix)
	if r.Method == "GET" {
		switch part {
		case "api/site-icon":
			a.icons.serve(w, r)
			return
		case "api/preferences":
			startup, se := startupEnabled()
			writeJSON(w, 200, map[string]any{"startupEnabled": startup, "startupSupported": se == nil, "closeToTray": true})
			return
		case "api/status":
			c := a.config()
			s := a.tor.snapshot()
			a.conn.Lock()
			pErr := a.proxyError
			a.conn.Unlock()
			enabled, msg := a.ownership.snapshot()
			if pErr != "" {
				msg = pErr
			}
			pending := runtime.GOOS == "windows" && a.desired.Load() && s.State == "ready" && !enabled && msg == ""
			writeJSON(w, 200, map[string]any{"tor": s, "config": map[string]any{"rules": c.Rules, "directApps": c.DirectApps, "faceitAppSelected": c.faceitAppSelected(routeLocalAppData()), "discordAppSelected": c.discordSelected(routeLocalAppData()), "region": c.Region, "bridgeSaved": c.Bridge != "", "theme": c.Theme, "reduceMotion": c.ReduceMotion, "welcomeDone": c.WelcomeDone, "browserButton": !c.BrowserButtonOff, "autoSiteIcons": !c.SiteIconAutoOff, "searchDirectEnabled": !c.SearchDirectOff}, "proxy": map[string]any{"enabled": enabled, "pending": pending, "message": msg}, "routing": a.router.routeSummary(), "metrics": a.metrics.snapshot(), "regionScan": a.regionScan.snapshot(time.Now()), "profiles": a.profiles.list(), "selectedProfile": c.ProfileID, "profileReady": xrayPath() != "", "importPending": hasImportLink(a.data), "version": version, "siteIconRev": a.icons.revision(), "update": a.updates.view(), "binaryUpdate": a.binaryUpdate.view(), "searchDirectEnabled": !c.SearchDirectOff, "searchDirectHosts": searchDirectHosts})
			return
		case "api/apps":
			offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
			if offset < 0 || offset > 5000 {
				offset = 0
			}
			c := a.config()
			q := strings.TrimSpace(r.URL.Query().Get("q"))
			points := []rune(q)
			if len(points) > 100 {
				q = string(points[:100])
			}
			take, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			if take <= 0 || take > 60 {
				take = 60
			}
			saved := c.DirectApps
			if r.URL.Query().Get("installed") == "1" {
				saved = nil
			}
			page := listRouteApps(offset, take, saved, q, r.URL.Query().Get("icons") != "0")
			writeJSON(w, 200, page)
			return
		}
	}
	if part == "api/action" && r.Method == "POST" {
		if r.Header.Get("Origin") != a.origin || r.Header.Get("X-Emberlane-Request") != "1" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "Forbidden", 403)
			return
		}
		defer r.Body.Close()
		var req action
		var more any
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32000))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(&more) != io.EOF {
			writeJSON(w, 400, map[string]string{"error": "Некорректный запрос."})
			return
		}
		var e error
		switch req.Op {
		case "connect":
			a.connect()
		case "connectBuiltin":
			a.connectBuiltin()
		case "disconnect":
			e = a.disconnect()
		case "regionScan":
			a.startRegionScan()
		case "regionScanCancel":
			a.regionScan.stop()
		case "ping":
			if a.metrics != nil {
				a.metrics.probe()
			}
		case "profileInstallRuntime":
			if runtime.GOOS != "windows" {
				e = errors.New("Модуль подписок доступен в Windows.")
			} else {
				e = installOfficialModule(r.Context())
			}
		case "profilePreview":
			p, err := a.profiles.preview(r.Context(), req.ProfileURL)
			if err != nil {
				e = err
				break
			}
			writeJSON(w, 200, map[string]any{"preview": p})
			return
		case "profileSave":
			e = a.profiles.save(req.PreviewID, req.ProfileName, req.ServerID)
		case "profileRefresh":
			if a.tor.inUse() || a.ownership.owns() {
				e = errors.New("Сначала отключи прокси.")
			} else {
				e = a.profiles.refresh(r.Context(), req.ProfileID)
			}
		case "profileUse", "profileDelete":
			e = a.editProfileChoice(req)
		case "profileTakeLink":
			writeJSON(w, 200, map[string]string{"url": takeImportLink(a.data)})
			return
		case "applySetupRoutes":
			e = a.applySetupRoutes(req.Hosts, req.Paths, checkSetupApps)
		case "updateInstall":
			e = a.startBinaryUpdate(req.Host)
		case "updateCancel":
			e = a.binaryUpdate.stop()
		case "updateCheck":
			if a.updates != nil {
				a.updates.start(true)
			}
		case "openUpdate":
			e = a.updates.open()
		case "siteIconsVisible":
			a.mu.Lock()
			if !a.cfg.SiteIconAutoOff {
				a.icons.visible()
			}
			a.mu.Unlock()
		case "searchDirect":
			if req.Enabled == nil {
				e = errors.New("Не указано состояние настройки.")
			} else {
				e = a.edit(func(c *Settings) error { c.SearchDirectOff = !*req.Enabled; return nil })
			}
		case "siteIconAuto":
			if req.Enabled == nil {
				e = errors.New("Не указано состояние настройки.")
			} else {
				e = a.edit(func(c *Settings) error { c.SiteIconAutoOff = !*req.Enabled; return nil })
			}
		case "siteIconRefresh":
			e = a.icons.refresh(req.Host)
		case "siteSet":
			if req.Enabled == nil {
				e = errors.New("Укажи состояние правила.")
			} else {
				e = a.setSiteScope(req.Host, *req.Enabled)
			}
		case "siteBatch":
			e = a.applySetupRoutes(req.Hosts, nil, nil)
		case "siteToggle":
			_, e = a.toggleSite(req.Host)
		case "discordDirectLaunch":
			e = launchDiscordDirect(req.Path, a.config().DirectApps)
		case "appToggle":
			e = a.toggleApp(req.Path)
		case "appBrowse":
			var app RouteApp
			app, e = pickRouteApp()
			if e == nil && app.Path != "" {
				e = a.toggleApp(app.Path)
			}
		case "appearance", "themePreview", "welcomeDone", "setupWindow", "browserButton", "startup":
			e = a.presentationAction(req)
		case "region":
			if !supported123Region(req.Region) {
				e = errors.New("Выбери страну из доступного списка.")
				break
			}
			e = a.edit(func(c *Settings) error { c.Region = req.Region; return nil })
		case "bridge":
			e = a.edit(func(c *Settings) error { c.Bridge = strings.TrimSpace(req.Bridge); return nil })
		case "quit":
			defer a.quit()
		default:
			e = errors.New("Неизвестное действие.")
		}
		if e != nil {
			writeJSON(w, 400, map[string]string{"error": e.Error()})
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		http.NotFound(w, r)
		return
	}
	if part == "" {
		part = "index.html"
	}
	ext := path.Ext(part)
	if !fs.ValidPath(part) || !(ext == ".html" || ext == ".css" || ext == ".js" || ext == ".svg" || ext == ".png" || ext == ".woff2") {
		http.NotFound(w, r)
		return
	}
	b, e := fs.ReadFile(assets, "web/"+part)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	m := mime.TypeByExtension(ext)
	if ext == ".js" {
		m = "text/javascript; charset=utf-8"
	} else if ext == ".css" {
		m = "text/css; charset=utf-8"
	}
	w.Header().Set("Content-Type", m)
	if r.Method != "HEAD" {
		_, _ = w.Write(b)
	}
}
func loopback() (net.Listener, error) { return net.Listen("tcp4", "127.0.0.1:0") }
func server(h http.Handler) *http.Server {
	return &http.Server{Handler: h, ReadHeaderTimeout: 4 * time.Second, IdleTimeout: 25 * time.Second, MaxHeaderBytes: 32 << 10}
}
func listenerServer(l net.Listener, s *http.Server) { go func() { _ = s.Serve(l) }() }
func digestToken() (string, error) {
	b := make([]byte, 24)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}
func startup() error {
	noBrowser := flag.Bool("no-browser", false, "QA: no Windows desktop integration")
	dataDir := flag.String("data-dir", "", "Override local storage directory")
	readyFile := flag.String("ready-file", "", "QA: record private dashboard URL")
	healthStage := flag.String("update-health", "", "Updater-owned health stage basename")
	resumeUpdate := flag.String("resume-update", "off", "Resume the actual pre-update route: off/builtin/profile")
	restore := flag.Bool("restore-proxy", false, "Restore system proxy if still owned by Flaryo")
	flag.Parse()
	root := *dataDir
	if root == "" {
		var e error
		root, e = os.UserConfigDir()
		if e != nil {
			return e
		}
		if runtime.GOOS == "windows" {
			if l := os.Getenv("LOCALAPPDATA"); filepath.IsAbs(l) {
				root = l
			}
		}
		root = filepath.Join(root, "Emberlane")
	}
	root, e := filepath.Abs(root)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	importLaunch := false
	if flag.NArg() > 0 {
		if flag.NArg() != 1 || *noBrowser || *restore {
			return errors.New("Некорректные параметры запуска.")
		}
		target, err := profileLink(flag.Arg(0))
		if err != nil {
			return err
		}
		if err = stashImportLink(root, target); err != nil {
			return err
		}
		importLaunch = true
	}
	release, e := instanceLock(root, *noBrowser)
	if e != nil {
		if importLaunch && revealProfileImport() {
			return nil
		}
		return e
	}
	defer release()
	owner := &proxyOwnership{dir: root}
	if *restore {
		return owner.deactivate()
	}
	if !*noBrowser && runtime.GOOS == "windows" {
		if e = owner.deactivate(); e != nil {
			owner.message = e.Error()
		}
	}
	cfg, e := loadSettings(root)
	if e != nil {
		return e
	}
	token, e := digestToken()
	if e != nil {
		return e
	}
	session, e := os.MkdirTemp(root, "run-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(session)
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	dash, e := loopback()
	if e != nil {
		return e
	}
	defer dash.Close()
	proxy, e := loopback()
	if e != nil {
		return e
	}
	defer proxy.Close()
	quit := make(chan struct{})
	var once sync.Once
	router := newRelay()
	router.setExclusions(cfg.directSites(), cfg.DirectApps)
	if e = owner.setSites(cfg.directSites()); e != nil {
		return e
	}
	a := &application{data: root, cfg: cfg, origin: "http://" + dash.Addr().String(), prefix: "/" + token + "/", proxyAddr: proxy.Addr().String(), router: router, tor: newTor(session, findEngine(filepath.Dir(exe)), router, root), ownership: owner, wakeProxy: make(chan struct{}, 1), metrics: newRouteMetrics(), profiles: newProfileBook(root), quit: func() { once.Do(func() { close(quit) }) }}
	var iconFetch siteIconFetch = fetchSiteIcon
	if *noBrowser && os.Getenv("EMBERLANE_QA_OFFLINE_ICONS") == "1" {
		iconFetch = nil
	}
	a.icons = newSiteIcons(root, cfg.Rules, iconFetch)
	defer a.icons.close()
	defer a.regionScan.close()
	a.updates = newReleaseChecker(root, updateRepository, version, a.fetchRelease, openPublicRelease)
	defer a.updates.close()
	defer a.binaryUpdate.close()
	if !*noBrowser {
		a.updates.autoLoop()
	}
	a.window.setTheme(cfg.Theme)
	a.window.setSetupMode(!cfg.WelcomeDone, cfg.ReduceMotion)
	a.tor.onState = a.requestProxyCheck
	router.dialTor = a.tor.dialTransport
	ds, rs := server(http.HandlerFunc(a.serve)), server(router.windowsProxy())
	listenerServer(dash, ds)
	listenerServer(proxy, rs)
	defer func() {
		a.window.close()
		if !*noBrowser && runtime.GOOS == "windows" {
			if e := a.disconnect(); e != nil {
				alert(e.Error())
			}
		} else {
			a.tor.stop()
		}
		router.shutdown()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = ds.Shutdown(ctx)
		_ = rs.Shutdown(ctx)
	}()
	if *readyFile != "" {
		b, _ := json.Marshal(map[string]string{"dashboard": a.dashboard(), "proxy": a.proxyAddr})
		if e = os.WriteFile(*readyFile, b, 0600); e != nil {
			return e
		}
		defer os.Remove(*readyFile)
	}
	if !*noBrowser {
		initRouteCatalog(root)
		if e = startTray(trayActions{Show: func() { a.updates.start(false); a.window.open(a.dashboard(), root) }, Quit: a.quit, Toggle: func() {
			if a.trayCanDisconnect() {
				if e := a.disconnect(); e != nil {
					alert(e.Error())
				}
			} else {
				a.connectBuiltin()
			}
		}, Connected: a.trayCanDisconnect, Report: func(e error) {
			if e != nil {
				alert(e.Error())
			}
		}}); e != nil {
			return e
		}
		defer stopTray()
		stopOverlay := startChromeOverlay(a.overlayWanted, a.isDirect, a.toggleSite)
		if stopOverlay != nil {
			defer stopOverlay()
		}
		a.window.open(a.dashboard(), root)
		if *healthStage != "" {
			if e := markBinaryUpdateHealthy(exe, *healthStage); e != nil {
				return e
			}
		}
		if *resumeUpdate == "builtin" {
			go a.connectBuiltin()
		} else if *resumeUpdate == "profile" {
			go a.connect()
		}
	} else if *readyFile == "" {
		fmt.Println(a.dashboard())
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	changed := false
	for {
		var tick <-chan time.Time
		if delay := a.proxyCheckDelay(); delay > 0 {
			if timer == nil {
				timer = time.NewTimer(delay)
			} else {
				timer.Reset(delay)
			}
			tick = timer.C
		}
		select {
		case <-stop:
			return nil
		case <-quit:
			return nil
		case <-a.wakeProxy:
			if timer != nil {
				timer.Stop()
			}
			changed = true
		case <-tick:
			changed = false
		}
		a.refreshProxy(!changed)
	}

}
func main() {
	configureMemory()
	if runDashboardWorker() {
		return
	}
	defer startIdleMemory()()
	if e := startup(); e != nil {
		alert(e.Error())
		os.Exit(1)
	}
}
