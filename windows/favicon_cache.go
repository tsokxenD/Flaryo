package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type iconAccess struct {
	sub bool
	seq uint64
}
type iconJob struct {
	h      string
	seq    uint64
	ctx    context.Context
	manual bool
}
type iconFlight struct {
	ctx    context.Context
	manual bool
	seq    uint64
	stop   context.CancelFunc
}
type siteIcons struct {
	mu      sync.Mutex
	allowed map[string]iconAccess
	pending map[string]iconFlight
	tried   map[string]time.Time
	seq     uint64
	rev     atomic.Uint64
	base    string
	fetch   siteIconFetch
	ctx     context.Context
	stop    context.CancelFunc
	workers sync.WaitGroup
	queue   chan iconJob
	backlog map[string]bool
}

func fileIconKey(h string) string {
	k := sha256.Sum256([]byte(h))
	return hex.EncodeToString(k[:]) + ".png"
}
func newSiteIcons(root string, rules []Rule, fetch siteIconFetch) *siteIcons {
	ctx, stop := context.WithCancel(context.Background())
	s := &siteIcons{base: filepath.Join(root, "site-icons-v1"), allowed: map[string]iconAccess{}, pending: map[string]iconFlight{}, tried: map[string]time.Time{}, fetch: fetch, queue: make(chan iconJob, 64), stop: stop, ctx: ctx}
	// Existing rules may read their prior cache; startup never contacts websites.
	s.backlog = make(map[string]bool)
	s.syncRules(rules, false)
	if ds, e := os.ReadDir(s.base); e == nil {
		known := map[string]bool{}
		for h := range s.allowed {
			known[fileIconKey(h)] = true
		}
		for _, d := range ds {
			n := d.Name()
			if !d.IsDir() && !known[n] && (len(n) == 68 && strings.HasSuffix(n, ".png") || strings.HasPrefix(n, ".writing-")) {
				_ = os.Remove(filepath.Join(s.base, n))
			}
		}
	}
	if fetch != nil {
		for i := 0; i < 3; i++ {
			s.workers.Add(1)
			go func() {
				defer s.workers.Done()
				for {
					select {
					case <-ctx.Done():
						return
					case j := <-s.queue:
						s.work(j)
					}
				}
			}()
		}
	}
	return s
}
func (s *siteIcons) close() {
	if s != nil {
		s.stop()
		s.workers.Wait()
	}
}
func (s *siteIcons) revision() uint64 {
	if s == nil {
		return 0
	}
	return s.rev.Load()
}
func (s *siteIcons) syncRules(rules []Rule, add bool) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	want := map[string]bool{}
	for _, r := range rules {
		h, e := siteIconHost(r.Host)
		if e == nil {
			want[h] = r.Subdomains
		}
	}
	for h, a := range s.allowed {
		v, keep := want[h]
		if keep && v == a.sub {
			continue
		}
		if old, ok := s.pending[h]; ok {
			old.stop()
			delete(s.pending, h)
		}
		delete(s.allowed, h)
		delete(s.backlog, h)
		delete(s.tried, h)
		if !keep {
			_ = os.Remove(filepath.Join(s.base, fileIconKey(h)))
			s.rev.Add(1)
		}
	}
	for h, sub := range want {
		if _, ok := s.allowed[h]; ok {
			continue
		}
		s.seq++
		s.allowed[h] = iconAccess{sub, s.seq}
		if add {
			s.backlog[h] = true
		}
	}
	s.pumpLocked()
}
func (s *siteIcons) visible() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for h := range s.allowed {
		s.backlog[h] = true
	}
	s.pumpLocked()
}

// Cache-only reads never schedule network work. A deliberate visit to Sites
// queues missing/stale saved icons, but the worker count and live queue stay
// bounded even if a restored profile contains hundreds of exceptions.
func (s *siteIcons) pumpLocked() {
	if s.ctx.Err() != nil || s.fetch == nil {
		return
	}
	for h := range s.backlog {
		if len(s.queue) >= cap(s.queue) {
			return
		}
		delete(s.backlog, h)
		_ = s.enqueue(h, false)
	}
}
func (s *siteIcons) enqueue(h string, manual bool) error {
	// caller owns mu. Bounded queue, rate limits repeated user refresh and prevents thundering herds.
	a, ok := s.allowed[h]
	if !ok {
		return errors.New("Для этого адреса значок недоступен.")
	}
	if s.fetch == nil || s.ctx.Err() != nil {
		return nil
	}
	if _, ok = s.pending[h]; ok {
		return nil
	}
	if at := s.tried[h]; !at.IsZero() && time.Since(at) < 15*time.Second {
		return nil
	}
	if !manual {
		if at := s.tried[h]; !at.IsZero() && time.Since(at) < time.Hour {
			return nil
		}
		if st, e := os.Lstat(filepath.Join(s.base, fileIconKey(h))); e == nil && st.Mode().IsRegular() && time.Since(st.ModTime()) < 30*24*time.Hour {
			return nil
		}
	}
	ctx, stop := context.WithCancel(s.ctx)
	s.pending[h] = iconFlight{ctx, manual, a.seq, stop}
	select {
	case s.queue <- iconJob{h, a.seq, ctx, manual}:
		return nil
	default:
		stop()
		delete(s.pending, h)
		return errors.New("Проверяется много значков. Попробуй позже.")
	}
}
func (s *siteIcons) refresh(raw string) error {
	if s == nil {
		return errSiteIconUnavailable
	}
	h, e := siteIconHost(raw)
	if e != nil {
		return e
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.enqueue(h, true)
}

// Check the live routing scope before each request, redirect and pinned dial.
// A wildcard may fetch its own asset subdomains; an exact rule never silently
// opts in another domain. No aggregate icon or tracking service is consulted.
func (s *siteIcons) jobAllows(j iconJob, dest string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.allowed[j.h]
	if !ok || a.seq != j.seq || j.ctx.Err() != nil || !iconOriginFamily(j.h, dest) {
		return false
	}
	for h := dest; ; {
		if rule, exists := s.allowed[h]; exists && (h == dest || rule.sub) {
			return true
		}
		_, tail, found := strings.Cut(h, ".")
		if !found {
			return false
		}
		h = tail
	}
}

func (s *siteIcons) work(j iconJob) {
	defer func() { s.mu.Lock(); s.pumpLocked(); s.mu.Unlock() }()
	if j.ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(j.ctx, 10*time.Second)
	defer cancel()
	check := func(dest string) bool {
		return ctx.Err() == nil && s.jobAllows(j, dest)
	}
	var b []byte
	var e error
	if check(j.h) {
		b, e = s.fetch(ctx, j.h, check)
	} else {
		e = errSiteIconUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p, ok := s.pending[j.h]; ok && p.seq == j.seq && p.ctx == j.ctx {
		defer p.stop()
		delete(s.pending, j.h)
	} else {
		return
	}
	a, ok := s.allowed[j.h]
	if !ok || a.seq != j.seq || j.ctx.Err() != nil {
		return
	}
	s.tried[j.h] = time.Now()
	if e != nil || ctx.Err() != nil || len(b) == 0 || len(b) > 32768 || !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		s.rev.Add(1)
		return
	}
	if os.MkdirAll(s.base, 0700) != nil {
		return
	}
	f, e := os.CreateTemp(s.base, ".writing-")
	if e != nil {
		return
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, e = f.Write(b)
	ce := f.Close()
	if e == nil && ce == nil && atomicSettingsReplace(tmp, filepath.Join(s.base, fileIconKey(j.h))) == nil {
		s.rev.Add(1)
	}
}
func (s *siteIcons) read(raw string) []byte {
	if s == nil {
		return nil
	}
	h, e := siteIconHost(raw)
	if e != nil {
		return nil
	}
	s.mu.Lock()
	a, ok := s.allowed[h]
	s.mu.Unlock()
	if !ok {
		return nil
	}
	path := filepath.Join(s.base, fileIconKey(h))
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 32768 {
		return nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(f, 32769))
	_ = f.Close()
	s.mu.Lock()
	a2, ok := s.allowed[h]
	s.mu.Unlock()
	if !ok || a.seq != a2.seq || e != nil || len(b) > 32768 || !bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
		return nil
	}
	return b
}
func (s *siteIcons) serve(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("host")
	if key == "" {
		key = r.URL.Query().Get("domain")
	}
	b := s.read(key)
	if b == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (s *siteIcons) cancelAutomatic() {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.backlog)
	for h, p := range s.pending {
		if !p.manual {
			p.stop()
			delete(s.pending, h)
		}
	}
}
