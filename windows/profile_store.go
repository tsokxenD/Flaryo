package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const profileMaxBody = 384 * 1024
const profileMaxStore = 1400 * 1024

type profileEntry struct {
	Usage   *profileUsage   `json:"usage,omitempty"`
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Source  string          `json:"source,omitempty"`
	Servers []profileServer `json:"servers"`
	Choice  int             `json:"choice"`
}
type publicServer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Protocol string `json:"protocol"`
}
type publicProfile struct {
	Usage      *profileUsage  `json:"usage,omitempty"`
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	ServerName string         `json:"serverName"`
	Protocol   string         `json:"protocol"`
	Servers    []publicServer `json:"servers"`
	ServerID   string         `json:"serverID"`
}
type publicProfilePreview struct {
	Usage   *profileUsage  `json:"usage,omitempty"`
	ID      string         `json:"id"`
	Title   string         `json:"title"`
	Servers []publicServer `json:"servers"`
}
type pendingProfile struct {
	entry  profileEntry
	expiry time.Time
}
type profileBook struct {
	mu        sync.Mutex
	root      string
	entries   []profileEntry
	pending   *pendingProfile
	crypt     func([]byte, bool) ([]byte, error)
	fetch     func(context.Context, string) (string, []profileServer, *profileUsage, error)
	fetching  bool
	loadError error
}

func newProfileBook(root string) *profileBook {
	b := &profileBook{root: root, crypt: profileCrypt, fetch: fetchPublicProfile}
	f, e := os.Open(filepath.Join(root, "profiles.dat"))
	if errors.Is(e, os.ErrNotExist) {
		return b
	}
	if e != nil {
		b.loadError = errors.New("Не удалось прочитать подписки.")
		return b
	}
	defer f.Close()
	encrypted, e := io.ReadAll(io.LimitReader(f, 2097153))
	if e != nil || len(encrypted) > 2097152 {
		b.loadError = errors.New("Не удалось прочитать подписки.")
		return b
	}
	raw, e := b.crypt(encrypted, false)
	if e != nil {
		b.loadError = e
		return b
	}
	defer clear(raw)
	if json.Unmarshal(raw, &b.entries) != nil {
		b.entries = nil
		b.loadError = errors.New("Не удалось прочитать подписки.")
	}
	return b
}
func neatProfileName(s string) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s))
	rr := []rune(s)
	if len(rr) > 70 {
		return string(rr[:70])
	}
	return s
}
func profileServersPublic(v []profileServer) []publicServer {
	out := make([]publicServer, 0, len(v))
	for i, s := range v {
		name := neatProfileName(s.Name)
		if name == "" {
			name = "Сервер " + strconv.Itoa(i+1)
		}
		out = append(out, publicServer{strconv.Itoa(i), name, "VLESS · " + strings.ToUpper(s.Security)})
	}
	return out
}
func (b *profileBook) list() []publicProfile {
	if b == nil {
		return []publicProfile{}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]publicProfile, 0, len(b.entries))
	for _, p := range b.entries {
		servers := profileServersPublic(p.Servers)
		s := publicServer{Name: "Выбери сервер", Protocol: "VLESS"}
		if p.Choice >= 0 && p.Choice < len(servers) {
			s = servers[p.Choice]
		}
		out = append(out, publicProfile{p.Usage, p.ID, p.Name, s.Name, s.Protocol, servers, s.ID})
	}
	return out
}
func (b *profileBook) get(id string) (profileServer, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, p := range b.entries {
		if p.ID == id && p.Choice >= 0 && p.Choice < len(p.Servers) {
			return p.Servers[p.Choice], true
		}
	}
	return profileServer{}, false
}
func profileFetchURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if len(raw) > 4096 {
		return nil, errors.New("Ссылка слишком длинная.")
	}
	u, e := url.Parse(raw)
	if e != nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Hostname() == "" || (u.Port() != "" && u.Port() != "443") {
		return nil, errors.New("Нужна обычная HTTPS-ссылка подписки от провайдера.")
	}
	if _, e = hostName(u.Hostname()); e != nil {
		return nil, errors.New("Не подходит адрес подписки.")
	}
	return u, nil
}
func fetchPublicProfile(ctx context.Context, raw string) (string, []profileServer, *profileUsage, error) {
	u, e := profileFetchURL(raw)
	if e != nil {
		return "", nil, nil, e
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) { return publicTCP(ctx, addr) }, DisableKeepAlives: true, MaxResponseHeaderBytes: 32768, TLSHandshakeTimeout: 5 * time.Second}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 9 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		req.Header.Del("Referer")
		if len(via) >= 3 || req.URL.Scheme != "https" || req.URL.User != nil || !strings.EqualFold(req.URL.Host, u.Host) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	return getProfileResponse(ctx, client, u)
}

func getProfileResponse(ctx context.Context, client *http.Client, u *url.URL) (string, []profileServer, *profileUsage, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if e != nil {
		return "", nil, nil, errors.New("Некорректная ссылка подписки.")
	}
	req.Header.Set("User-Agent", "Emberlane subscription importer")
	req.Header.Set("Accept", "application/json, text/plain, */*")
	res, e := client.Do(req)
	if e != nil {
		return "", nil, nil, errors.New("Не удалось получить подписку. Проверь доступ к сервису.")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", nil, nil, errors.New("Сервис не выдал открытую подписку. Проверь срок и совместимость ссылки.")
	}
	body, e := io.ReadAll(io.LimitReader(res.Body, profileMaxBody+1))
	if e != nil || len(body) > profileMaxBody {
		return "", nil, nil, errors.New("Подписка слишком большая или ответ неполный.")
	}
	defer clear(body)
	name, serv, e := parseProfileSubscription(body, res.Header.Get("profile-title"))
	if e != nil {
		return "", nil, nil, errors.New("В подписке не найдено поддерживаемых открытых серверов VLESS.")
	}
	return name, serv, subscriptionUsage(res.Header.Get("subscription-userinfo"), body, time.Now()), nil
}
func (b *profileBook) preview(ctx context.Context, raw string) (publicProfilePreview, error) {
	b.mu.Lock()
	if b.fetching {
		b.mu.Unlock()
		return publicProfilePreview{}, errors.New("Подписка уже загружается.")
	}
	b.fetching = true
	b.pending = nil
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.fetching = false; b.mu.Unlock() }()
	name, servers, usage, e := b.fetch(ctx, raw)
	if e != nil {
		return publicProfilePreview{}, e
	}
	if len(servers) == 0 || len(servers) > 100 {
		return publicProfilePreview{}, errors.New("Получен неподдерживаемый список серверов.")
	}
	id, e := digestToken()
	if e != nil {
		return publicProfilePreview{}, errors.New("Не удалось подготовить импорт.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if name == "" {
		name = "Подключение " + strconv.Itoa(len(b.entries)+1)
	}
	entry := profileEntry{ID: id, Name: name, Source: strings.TrimSpace(raw), Servers: servers, Choice: 0, Usage: usage}
	b.pending = &pendingProfile{entry, time.Now().Add(5 * time.Minute)}
	return publicProfilePreview{usage, id, name, profileServersPublic(servers)}, nil
}
func (b *profileBook) writeLocked(entries []profileEntry) error {
	if b.loadError != nil {
		return b.loadError
	}
	buf, e := json.Marshal(entries)
	if e != nil || len(buf) > profileMaxStore {
		return errors.New("Достигнут предел хранилища подписок.")
	}
	defer clear(buf)
	encrypted, e := b.crypt(buf, true)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(b.root, "profile-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, ew := f.Write(encrypted)
	es := f.Sync()
	ec := f.Close()
	if ew != nil || es != nil || ec != nil {
		return errors.New("Не удалось сохранить подписки.")
	}
	if e = atomicSettingsReplace(f.Name(), filepath.Join(b.root, "profiles.dat")); e != nil {
		return errors.New("Не удалось сохранить подписки.")
	}
	b.entries = entries
	return nil
}
func (b *profileBook) save(previewID, name, server string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.pending == nil || b.pending.entry.ID != previewID || !time.Now().Before(b.pending.expiry) {
		return errors.New("Открой предпросмотр подписки снова.")
	}
	if len(b.entries) >= 40 {
		return errors.New("Можно сохранить не больше 40 подписок.")
	}
	p := b.pending.entry
	i, e := strconv.Atoi(server)
	if e != nil || i < 0 || i >= len(p.Servers) {
		return errors.New("Выбери сервер.")
	}
	if name = neatProfileName(name); name != "" {
		p.Name = name
	}
	p.Choice = i
	if e = b.writeLocked(append(append([]profileEntry{}, b.entries...), p)); e != nil {
		return e
	}
	b.pending = nil
	return nil
}
func (b *profileBook) refresh(ctx context.Context, id string) error {
	b.mu.Lock()
	if b.fetching {
		b.mu.Unlock()
		return errors.New("Подписка уже загружается.")
	}
	var old profileEntry
	for _, p := range b.entries {
		if p.ID == id {
			old = p
			break
		}
	}
	if old.Source == "" {
		b.mu.Unlock()
		return errors.New("У подписки нет сохранённого адреса.")
	}
	b.fetching = true
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.fetching = false; b.mu.Unlock() }()
	_, servers, usage, e := b.fetch(ctx, old.Source)
	if e != nil {
		return e
	}
	if len(servers) == 0 || len(servers) > 100 {
		return errors.New("Получен неподдерживаемый список серверов.")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	entries := append([]profileEntry{}, b.entries...)
	for i, v := range entries {
		if v.ID != id || v.Source != old.Source {
			continue
		}
		choice := 0
		match := false
		if v.Choice >= 0 && v.Choice < len(v.Servers) {
			key := v.Servers[v.Choice]
			for j, q := range servers {
				if q.Address == key.Address && q.Port == key.Port && q.UUID == key.UUID && q.Security == key.Security {
					choice = j
					match = true
					break
				}
			}
		}
		if !match {
			choice = -1
		}
		v.Servers, v.Choice, v.Usage = servers, choice, usage
		entries[i] = v
		return b.writeLocked(entries)
	}
	return errors.New("Подписка не найдена.")
}
func (b *profileBook) edit(id, server string, remove bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	i, e := strconv.Atoi(server)
	out := append([]profileEntry{}, b.entries...)
	for at, p := range out {
		if p.ID == id {
			if remove {
				return b.writeLocked(append(out[:at], out[at+1:]...))
			}
			if e != nil || i < 0 || i >= len(p.Servers) {
				return errors.New("Выбери сервер.")
			}
			out[at].Choice = i
			return b.writeLocked(out)
		}
	}
	return errors.New("Подписка не найдена.")
}

// The launcher may be a second instance. Hand off only an encrypted, short
// lived draft. A clicked link never causes an outbound request or activation.
func stashImportLink(root, target string) error {
	env := struct {
		URL string
		At  time.Time
	}{target, time.Now()}
	v, e := json.Marshal(env)
	if e != nil {
		return e
	}
	defer clear(v)
	v, e = profileCrypt(v, true)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(root, "import-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, ew := f.Write(v)
	ec := f.Close()
	if ew != nil || ec != nil {
		return errors.New("Не удалось передать ссылку в Emberlane.")
	}
	return atomicSettingsReplace(f.Name(), filepath.Join(root, "pending-import.dat"))
}
func hasImportLink(root string) bool {
	p := filepath.Join(root, "pending-import.dat")
	s, e := os.Stat(p)
	if e != nil || !s.Mode().IsRegular() {
		return false
	}
	if time.Since(s.ModTime()) > 5*time.Minute {
		_ = os.Remove(p)
		return false
	}
	return true
}
func takeImportLink(root string) string {
	p := filepath.Join(root, "pending-import.dat")
	if !hasImportLink(root) {
		return ""
	}
	f, e := os.Open(p)
	if e != nil {
		return ""
	}
	v, e := io.ReadAll(io.LimitReader(f, 12000))
	f.Close()
	_ = os.Remove(p)
	if e != nil || len(v) >= 12000 {
		return ""
	}
	raw, e := profileCrypt(v, false)
	if e != nil {
		return ""
	}
	defer clear(raw)
	var env struct {
		URL string
		At  time.Time
	}
	if json.Unmarshal(raw, &env) != nil || time.Since(env.At) > 5*time.Minute || time.Since(env.At) < 0 {
		return ""
	}
	if _, e = profileFetchURL(env.URL); e != nil {
		return ""
	}
	return env.URL
}
