//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var arDiskRoot string
var arDiskMu sync.Mutex

func initRouteCatalog(root string) {
	arDiskRoot = filepath.Join(root, "app-icons-v2")
	_ = os.MkdirAll(arDiskRoot, 0700)
	go func() {
		time.Sleep(300 * time.Millisecond)
		_, _ = arCatalogApps()
		arDiskMu.Lock()
		defer arDiskMu.Unlock()
		n := 0
		if entries, e := os.ReadDir(arDiskRoot); e == nil {
			for _, f := range entries {
				n++
				if f.IsDir() {
					continue
				}
				if info, e := f.Info(); e == nil && (time.Since(info.ModTime()) > 45*24*time.Hour || n > 700) && strings.HasSuffix(f.Name(), ".png64") {
					_ = os.Remove(filepath.Join(arDiskRoot, f.Name()))
				}
			}
		}
	}()
}
func arCacheFile(path string) string {
	if arDiskRoot == "" {
		return ""
	}
	st, e := os.Stat(path)
	if e != nil || !st.Mode().IsRegular() {
		return ""
	}
	d := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d", strings.ToLower(path), st.Size(), st.ModTime().UnixNano())))
	return filepath.Join(arDiskRoot, hex.EncodeToString(d[:])+".png64")
}
func arDiskGet(f string) string {
	if f == "" {
		return ""
	}
	st, e := os.Stat(f)
	if e != nil || st.Size() > 12000 || st.Size() < 40 {
		return ""
	}
	b, e := os.ReadFile(f)
	if e != nil {
		return ""
	}
	if !strings.HasPrefix(string(b), "data:image/png;base64,") {
		return ""
	}
	p, e := base64.StdEncoding.DecodeString(string(b[22:]))
	if e != nil || len(p) < 8 || string(p[:8]) != "\x89PNG\r\n\x1a\n" {
		return ""
	}
	return string(b)
}
func arDiskPut(f, s string) {
	if f == "" || len(s) > 12000 {
		return
	}
	arDiskMu.Lock()
	defer arDiskMu.Unlock()
	tmp := f + ".next"
	if os.WriteFile(tmp, []byte(s), 0600) == nil {
		_ = atomicSettingsReplace(tmp, f)
	}
	_ = os.Remove(tmp)
}
