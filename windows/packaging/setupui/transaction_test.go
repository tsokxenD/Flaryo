package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestTransaction(t *testing.T) {
	for _, mode := range []string{"clean", "upgrade", "failure", "corrupt", "foreign", "invalid-dir", "nested-link"} {
		t.Run(mode, func(t *testing.T) {
			base := t.TempDir()
			src := filepath.Join(base, "source")
			target := filepath.Join(base, "dest", "Flaryo")
			os.MkdirAll(src, 0700)
			var files []payloadFile
			for _, n := range []string{"app.exe", "sub/data", "other"} {
				b := []byte("new-" + n)
				p := filepath.Join(src, n)
				os.MkdirAll(filepath.Dir(p), 0700)
				os.WriteFile(p, b, 0600)
				files = append(files, payloadFile{n, fmt.Sprintf("%x", sha256.Sum256(b)), int64(len(b))})
			}
			upgrade := mode == "upgrade" || mode == "failure" || mode == "nested-link"
			if mode != "clean" {
				os.MkdirAll(target, 0700)
			}
			if upgrade || mode == "foreign" {
				os.WriteFile(filepath.Join(target, "app.exe"), []byte("old"), 0600)
				os.WriteFile(filepath.Join(target, "my.txt"), []byte("mine"), 0600)
			}
			if mode == "corrupt" {
				os.WriteFile(filepath.Join(src, "sub", "data"), []byte("bad"), 0600)
			}
			if mode == "invalid-dir" {
				os.Remove(target)
				os.WriteFile(target, []byte("mine"), 0600)
			}
			if mode == "nested-link" {
				if e := os.Symlink(base, filepath.Join(target, "sub")); e != nil {
					t.Skip(e)
				}
			}
			moves := 0
			last := 0
			e := transact(src, target, files, upgrade, func(n int) {
				if n < last {
					t.Fatal(n, last)
				}
				last = n
			}, func(a, b string) error {
				moves++
				if mode == "failure" && moves == 4 {
					return errors.New("injected write failure")
				}
				return os.Rename(a, b)
			})
			if mode == "clean" || mode == "upgrade" {
				if e != nil || last != 91 {
					t.Fatalf("error %v", e)
				}
				b, _ := os.ReadFile(filepath.Join(target, "app.exe"))
				if string(b) != "new-app.exe" {
					t.Fatal(string(b))
				}
			} else {
				if e == nil {
					t.Fatal("accepted invalid case")
				}
				if upgrade || mode == "foreign" {
					b, _ := os.ReadFile(filepath.Join(target, "app.exe"))
					if string(b) != "old" {
						t.Fatal("old app lost")
					}
				}
			}
			if upgrade || mode == "foreign" {
				b, _ := os.ReadFile(filepath.Join(target, "my.txt"))
				if string(b) != "mine" {
					t.Fatal("personal file lost")
				}
			}
		})
	}
}
