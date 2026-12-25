// Package updatebundle implements the deliberately small Windows in-app update
// contract. It cannot touch user profiles, engine config, shortcuts or runtime.
package updatebundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const MaxArchive = 80 << 20
const MaxBinary = 35 << 20

var Names = []string{"Flaryo-Updater.exe", "Emberlane.exe"}
var versionRE = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})[a-z]?$`)

type Manifest struct {
	Version string  `json:"version"`
	Files   []Entry `json:"files"`
}
type Entry struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}
type Bundle struct {
	Manifest Manifest
	Files    map[string][]byte
}

func Sum(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func ValidDigest(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && s == strings.ToLower(s)
}
func GoodVersion(s string) bool { return versionRE.MatchString(s) }
func DigestFile(path string) (string, error) {
	f, e := os.Open(path)
	if e != nil {
		return "", e
	}
	defer f.Close()
	h := sha256.New()
	n, e := io.Copy(h, io.LimitReader(f, MaxBinary+1))
	if e != nil {
		return "", e
	}
	if n == 0 || n > MaxBinary {
		return "", errors.New("неверный размер файла")
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func Verify(path, digest string, size int64, version string) (Bundle, error) {
	var out Bundle
	if !ValidDigest(digest) || !GoodVersion(version) || size < 1 || size > MaxArchive {
		return out, errors.New("Некорректная информация о выпуске")
	}
	f, e := os.Open(path)
	if e != nil {
		return out, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || info.Size() != size {
		return out, errors.New("Размер скачанного обновления не совпал")
	}
	h := sha256.New()
	if n, e := io.Copy(h, io.LimitReader(f, size+1)); e != nil || n != size || fmt.Sprintf("%x", h.Sum(nil)) != digest {
		return out, errors.New("SHA-256 не совпал; замена файлов отменена")
	}
	r, e := zip.NewReader(f, size)
	if e != nil || len(r.File) != 3 {
		return out, errors.New("Неожиданный состав ZIP")
	}
	members := map[string][]byte{}
	for _, z := range r.File {
		// Exact root filenames only; do not extract paths from the archive.
		limit := int64(MaxBinary)
		switch z.Name {
		case "manifest.json":
			limit = 16384
		case Names[0], Names[1]:
		default:
			return out, errors.New("Лишний файл в архиве обновления")
		}
		if _, ok := members[z.Name]; ok || !z.Mode().IsRegular() || z.UncompressedSize64 == 0 || z.UncompressedSize64 > uint64(limit) {
			return out, errors.New("Некорректная запись ZIP")
		}
		f, e := z.Open()
		if e != nil {
			return out, e
		}
		b, e := io.ReadAll(io.LimitReader(f, limit+1))
		f.Close()
		if e != nil || len(b) == 0 || int64(len(b)) > limit || uint64(len(b)) != z.UncompressedSize64 {
			return out, errors.New("Повреждённая запись ZIP")
		}
		members[z.Name] = b
	}
	var mf Manifest
	if json.Unmarshal(members["manifest.json"], &mf) != nil || mf.Version != version || len(mf.Files) != 2 {
		return out, errors.New("Не совпала версия манифеста")
	}
	out.Files = map[string][]byte{}
	out.Manifest = mf
	for _, ent := range mf.Files {
		if ent.Name != Names[0] && ent.Name != Names[1] {
			return Bundle{}, errors.New("Неизвестное имя бинарного файла")
		}
		b, ok := members[ent.Name]
		if _, repeat := out.Files[ent.Name]; !ok || repeat || ent.Size != int64(len(b)) || ent.SHA256 != Sum(b) {
			return Bundle{}, errors.New("Контрольная сумма файла не совпала")
		}
		// Validate x64 native executable, not arbitrary data or a script.
		p, e := pe.NewFile(bytes.NewReader(b))
		if e != nil {
			return Bundle{}, errors.New("Файл не является приложением Windows x64")
		}
		machine := p.Machine
		p.Close()
		if machine != pe.IMAGE_FILE_MACHINE_AMD64 {
			return Bundle{}, errors.New("Файл не является приложением Windows x64")
		}
		out.Files[ent.Name] = b
	}
	return out, nil
}
func WriteExclusive(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	return ce
}
func Regular(path string) bool {
	i, e := os.Lstat(path)
	return e == nil && i.Mode().IsRegular() && i.Mode()&os.ModeSymlink == 0
}
func CanonicalDir(p string) (string, error) {
	a, e := filepath.Abs(p)
	if e != nil {
		return "", e
	}
	b, e := filepath.EvalSymlinks(a)
	if e != nil || !strings.EqualFold(a, b) {
		return "", errors.New("Папка обновления содержит ссылку или недоступна")
	}
	i, e := os.Stat(a)
	if e != nil || !i.IsDir() {
		return "", errors.New("Папка обновления недоступна")
	}
	return a, nil
}

type Replace func(src, dst string) error

// Apply has two managed files. Fully prepare new files/backups first, then swap
// with same-volume atomic replacement. Never remove profile data or any files
// absent from the allowlist. Return an idempotent rollback for launch failures.
func Apply(dir, stage string, b Bundle, replace Replace) (rollback func() error, err error) {
	if len(b.Files) != len(Names) || replace == nil {
		return nil, errors.New("Неполное обновление")
	}
	checked, e := CanonicalDir(dir)
	if e != nil {
		return nil, e
	}
	s, e := CanonicalDir(stage)
	if e != nil || !strings.EqualFold(filepath.Dir(s), checked) || !strings.HasPrefix(filepath.Base(s), ".flaryo-update-") {
		return nil, errors.New("Неверная папка подготовки")
	}
	for _, name := range Names {
		path := filepath.Join(dir, name)
		bytes, ok := b.Files[name]
		if !Regular(path) || !ok {
			return nil, errors.New("Не удалось подтвердить установленный файл")
		}
		old, e := os.ReadFile(path)
		if e != nil || len(old) > MaxBinary {
			return nil, errors.New("Не удалось сохранить старую копию")
		}
		if e = WriteExclusive(filepath.Join(stage, "old-"+name), old); e != nil {
			return nil, e
		}
		if e = WriteExclusive(filepath.Join(stage, "new-"+name), bytes); e != nil {
			return nil, e
		}
	}
	changed := []string{}
	rb := func() error {
		var failures []string
		for i := len(changed) - 1; i >= 0; i-- {
			n := changed[i]
			p := filepath.Join(stage, "old-"+n)
			if !Regular(p) {
				continue
			}
			if e := replace(p, filepath.Join(dir, n)); e != nil {
				failures = append(failures, n)
			}
		}
		if len(failures) > 0 {
			return errors.New("Не удалось восстановить " + strings.Join(failures, ", "))
		}
		return nil
	}
	for _, n := range Names {
		if e := replace(filepath.Join(stage, "new-"+n), filepath.Join(dir, n)); e != nil {
			if er := rb(); er != nil {
				return nil, fmt.Errorf("Сбой замены и отката: %w", er)
			}
			return nil, fmt.Errorf("Сбой замены; предыдущая версия восстановлена: %w", e)
		}
		changed = append(changed, n)
	}
	return rb, nil
}
