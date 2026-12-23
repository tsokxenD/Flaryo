// Copy and verify in scratch on the destination volume before touching live files.
// Roll back only known payload names; never recursively delete an installation.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type payloadFile struct {
	Name string `json:"name"`
	SHA  string `json:"sha256"`
	Size int64  `json:"size"`
}
type moveFn func(string, string) error

func regular(st os.FileInfo) bool { return st.Mode().IsRegular() && st.Mode()&os.ModeSymlink == 0 }
func safeRel(s string) bool {
	return filepath.IsLocal(filepath.FromSlash(s)) && s != "" && s != "." && s == filepath.ToSlash(filepath.Clean(filepath.FromSlash(s))) && !strings.ContainsAny(s, ":*?\"<>|\\")
}
func noLinks(s string) error {
	for at := s; ; at = filepath.Dir(at) {
		st, e := os.Lstat(at)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if e == nil && st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return errors.New("link or irregular path")
		}
		if at == filepath.Dir(at) {
			return nil
		}
	}
}
func checkCopy(source, dest string, entry payloadFile) error {
	if !safeRel(entry.Name) {
		return errors.New("unsafe name")
	}
	if e := noLinks(source); e != nil {
		return e
	}
	st, e := os.Stat(source)
	if e != nil || !regular(st) {
		return errors.New("missing regular file")
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return e
	}
	in, e := os.Open(source)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dest, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(out, h), in)
	ce := out.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if n == 0 || (entry.Size >= 0 && n != entry.Size) || (entry.SHA != "" && hex.EncodeToString(h.Sum(nil)) != entry.SHA) {
		return fmt.Errorf("payload verification: %s", entry.Name)
	}
	return nil
}
func transact(src, target string, files []payloadFile, upgrade bool, prog func(int), move moveFn) (err error) {
	if len(files) < 1 || move == nil || prog == nil {
		return errors.New("empty transaction")
	}
	if e := noLinks(target); e != nil {
		return e
	}
	parent := filepath.Dir(target)
	if e := os.MkdirAll(parent, 0700); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp(parent, ".flaryo-transaction-")
	if e != nil {
		return e
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(tmp)
		}
	}()
	stage := filepath.Join(tmp, "new")
	backup := filepath.Join(tmp, "backup")
	seen := make(map[string]bool, len(files))
	for i, f := range files {
		key := strings.ToLower(f.Name)
		if !safeRel(f.Name) || seen[key] {
			return errors.New("bad payload manifest")
		}
		seen[key] = true
		r := filepath.FromSlash(f.Name)
		if e = checkCopy(filepath.Join(src, r), filepath.Join(stage, r), f); e != nil {
			return e
		}
		prog(67 + (i+1)*16/len(files))
	}
	if e = noLinks(target); e != nil {
		return e
	}
	if !upgrade {
		st, e := os.Lstat(target)
		emptyExisted := e == nil
		if e == nil {
			if !st.IsDir() {
				return errors.New("expected empty folder")
			}
			entries, e := os.ReadDir(target)
			if e != nil || len(entries) != 0 {
				return errors.New("folder not empty")
			}
			if e = os.Remove(target); e != nil {
				return e
			}
		} else if !os.IsNotExist(e) {
			return e
		}
		if e = move(stage, target); e != nil {
			if emptyExisted {
				_ = os.Mkdir(target, 0700)
			}
			return e
		}
		prog(91)
		return nil
	}
	type change struct {
		r        string
		old, new bool
	}
	var changes []change
	dirs := map[string]bool{}
	// Preflight all individual destination names (including junction ancestors).
	for _, f := range files {
		out := filepath.Join(target, filepath.FromSlash(f.Name))
		if e = noLinks(out); e != nil {
			return e
		}
		st, e := os.Lstat(out)
		if e == nil && !regular(st) {
			return errors.New("non-file at payload destination")
		}
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		for d := filepath.Dir(out); d != target && d != filepath.Dir(d); d = filepath.Dir(d) {
			st, e := os.Lstat(d)
			if os.IsNotExist(e) {
				dirs[d] = true
			} else if e != nil || !st.IsDir() {
				return errors.New("directory unavailable")
			}
		}
	}
	defer func() {
		if err == nil {
			return
		}
		var rollbackErr error
		for i := len(changes) - 1; i >= 0; i-- {
			ch := changes[i]
			out := filepath.Join(target, ch.r)
			if ch.new {
				if e := os.Remove(out); e != nil {
					rollbackErr = e
					continue
				}
			}
			if ch.old {
				if e := os.Rename(filepath.Join(backup, ch.r), out); e != nil {
					rollbackErr = e
				}
			}
		}
		var all []string
		for d := range dirs {
			all = append(all, d)
		}
		sort.Slice(all, func(a, b int) bool { return len(all[a]) > len(all[b]) })
		for _, d := range all {
			_ = os.Remove(d)
		}
		if rollbackErr != nil {
			keep = true
			err = fmt.Errorf("rollback incomplete; backups retained: %s: %w", backup, rollbackErr)
		}
	}()
	for i, f := range files {
		r := filepath.FromSlash(f.Name)
		out := filepath.Join(target, r)
		if e = noLinks(out); e != nil {
			return e
		}
		if e = os.MkdirAll(filepath.Dir(out), 0700); e != nil {
			return e
		}
		changes = append(changes, change{r: r})
		ch := &changes[len(changes)-1]
		if _, e = os.Lstat(out); e == nil {
			b := filepath.Join(backup, r)
			if e = os.MkdirAll(filepath.Dir(b), 0700); e != nil {
				return e
			}
			if e = move(out, b); e != nil {
				return e
			}
			ch.old = true
		} else if !os.IsNotExist(e) {
			return e
		}
		if e = move(filepath.Join(stage, r), out); e != nil {
			return e
		}
		ch.new = true
		prog(83 + (i+1)*8/len(files))
	}
	return nil
}
