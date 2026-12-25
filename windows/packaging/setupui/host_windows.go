// Local installer window. No HTTP server, elevated privilege, external HTML or downloaded plugins.
package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	web "github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

//go:embed view.html
var html string

//go:embed inter.woff2
var font []byte

//go:embed mark.svg
var icon []byte
var version = "1.0.1a"
var previewOnly = "0"
var user = syscall.NewLazyDLL("user32.dll")
var kern = syscall.NewLazyDLL("kernel32.dll")
var shel = syscall.NewLazyDLL("shell32.dll")
var ole = syscall.NewLazyDLL("ole32.dll")
var ctl = syscall.NewLazyDLL("comctl32.dll")

func u(s string) *uint16 { return syscall.StringToUTF16Ptr(s) }

func token() string {
	var a [16]byte
	if _, e := rand.Read(a[:]); e != nil {
		panic(e)
	}
	return hex.EncodeToString(a[:])
}
func js(a any) string { b, _ := json.Marshal(a); return string(b) }

type obj = map[string]any

var busy atomic.Bool
var completed atomic.Bool

const prereq = "Не удалось запустить интерфейс установки. Установите или восстановите Microsoft Edge WebView2 Runtime. Скачать его можно с официального сайта Microsoft: https://developer.microsoft.com/microsoft-edge/webview2/ . Flaryo не устанавливался."

func warn(s string) {
	user.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(u(s))), uintptr(unsafe.Pointer(u("Установка Flaryo"))), 0x30)
}
func ini(f, section, key string) string {
	var b [2048]uint16
	kern.NewProc("GetPrivateProfileStringW").Call(uintptr(unsafe.Pointer(u(section))), uintptr(unsafe.Pointer(u(key))), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(u(f))))
	return syscall.UTF16ToString(b[:])
}
func parentExe() (string, error) {
	h, e := windows.OpenProcess(0x1000, false, uint32(os.Getppid()))
	if e != nil {
		return "", e
	}
	defer windows.CloseHandle(h)
	var b [32768]uint16
	n := uint32(len(b))
	r, _, e := kern.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "", e
	}
	return syscall.UTF16ToString(b[:n]), nil
}

func validate(s string, upgrade, write bool) error {
	if !filepath.IsAbs(s) || len(filepath.VolumeName(s)) != 2 || s != filepath.Clean(s) || len(syscall.StringToUTF16(s)) > 190 || strings.ContainsAny(s, "\x00\n\r\"*?<>|") || (!strings.EqualFold(filepath.Base(s), "Flaryo") && !upgrade) {
		return errors.New("Выберите короткий путь на локальном диске.")
	}
	typ, _, _ := kern.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(u(filepath.VolumeName(s) + string(os.PathSeparator)))))
	if typ != 3 {
		return errors.New("Установка доступна только на локальный диск.")
	}
	first := ""
	for dir := s; ; dir = filepath.Dir(dir) {
		info, e := os.Lstat(dir)
		if e == nil {
			attr, e := syscall.GetFileAttributes(u(dir))
			if e != nil || attr&0x400 != 0 || !info.IsDir() {
				return errors.New("Путь содержит ссылку или не является папкой.")
			}
			if first == "" {
				first = dir
			}
		} else if !os.IsNotExist(e) {
			return errors.New("Нет доступа к выбранной папке.")
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if first == "" {
		return errors.New("Диск недоступен.")
	}
	if first == s {
		if upgrade {
			b, e := os.ReadFile(filepath.Join(s, "Emberlane.Installation"))
			if e != nil || string(b) != "Emberlane.UserInstall.1" {
				return errors.New("Установленная копия не подтверждена.")
			}
		} else {
			entries, e := os.ReadDir(s)
			if e != nil || len(entries) > 0 {
				return errors.New("Выбранная папка Flaryo должна быть пустой.")
			}
		}
	} else if upgrade {
		return errors.New("Сохранённая папка не найдена.")
	}
	if write {
		fp, e := os.CreateTemp(first, ".flaryo-write-")
		if e != nil {
			return errors.New("Нет прав записи. Выберите папку в своём профиле.")
		}
		name := fp.Name()
		fp.Close()
		if os.Remove(name) != nil {
			return errors.New("Не удалось проверить запись в выбранную папку.")
		}
		var free uint64
		ok, _, _ := kern.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(u(first))), uintptr(unsafe.Pointer(&free)), 0, 0)
		if ok == 0 || free < 160*1024*1024 {
			return errors.New("Для установки необходимо не менее 160 МБ свободного места.")
		}
	}
	return nil
}
func asbit(x bool) string {
	if x {
		return "1"
	}
	return "0"
}
func writeRecipe(f, path string, d, m, r bool) error {
	if strings.ContainsAny(path, "\r\n") {
		return errors.New("invalid path")
	}
	s := "[choices]\r\npath=" + path + "\r\ndesktop=" + asbit(d) + "\r\nstart=" + asbit(m) + "\r\nstartup=" + asbit(r) + "\r\n"
	units, e := syscall.UTF16FromString(s)
	if e != nil {
		return e
	}
	b := []byte{255, 254}
	for _, v := range units[:len(units)-1] {
		b = append(b, byte(v), byte(v>>8))
	}
	return os.WriteFile(f, b, 0600)
}
func main() {
	if previewOnly != "1" && len(os.Args) == 3 && os.Args[1] == "--commit" {
		os.Exit(commitPayload(os.Args[2]))
	}
	os.Exit(run())
}
func run() int {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	preview := previewOnly == "1" || (len(os.Args) == 2 && strings.EqualFold(os.Args[1], "/PREVIEW"))
	def := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Flaryo")
	path := def
	cap := token()
	backend := ""
	upgrade := false
	foreign := false
	desk, menu, startup := true, true, false
	if !preview {
		if len(os.Args) != 3 || os.Args[1] != "--parent" {
			return 90
		}
		cfg := os.Args[2]
		parent, e := parentExe()
		backend = ini(cfg, "ui", "backend")
		if e != nil || backend == "" || !strings.EqualFold(filepath.Clean(backend), filepath.Clean(parent)) {
			return 90
		}
		path = ini(cfg, "ui", "path")
		upgrade = ini(cfg, "ui", "upgrade") == "1"
		foreign = ini(cfg, "ui", "foreign") == "1"
		desk = ini(cfg, "ui", "desktop") == "1"
		menu = ini(cfg, "ui", "start") == "1"
		startup = ini(cfg, "ui", "startup") == "1"
	}
	var ready atomic.Bool
	go func() {
		time.Sleep(35 * time.Second)
		if !ready.Load() {
			if preview {
				warn(prereq)
			}
			os.Exit(90)
		}
	}()
	v, e := webviewloader.GetInstalledVersion()
	if e != nil || v == "" {
		if preview {
			warn(prereq)
		}
		return 90
	}
	dpi := user.NewProc("SetThreadDpiAwarenessContext")
	if dpi.Find() == nil {
		dpi.Call(^uintptr(3))
	}
	hr, _, _ := ole.NewProc("OleInitialize").Call(0)
	if failed(hr) {
		if preview {
			warn("Не удалось инициализировать интерфейс Windows.")
		}
		return 90
	}
	defer ole.NewProc("OleUninitialize").Call()
	temp, e := os.MkdirTemp("", "Flaryo-WebView-")
	if e != nil {
		return 90
	}
	defer os.RemoveAll(temp)
	w := web.NewWithOptions(web.WebViewOptions{DataPath: temp, AutoFocus: true, WindowOptions: web.WindowOptions{Title: "Установка Flaryo", Width: 700, Height: 575, Center: true, IconId: 1}})
	if w == nil {
		return 90
	}
	defer w.Destroy()
	hwnd := uintptr(w.Window())
	scale := uintptr(96)
	dp := user.NewProc("GetDpiForWindow")
	if dp.Find() == nil {
		if d, _, _ := dp.Call(hwnd); d >= 96 && d <= 480 {
			scale = d
		}
	}
	var bounds struct{ l, t, r, b int32 }
	user.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&bounds)), 0)
	cw, ch := int(684*scale/96), int(525*scale/96)
	if mw := int(bounds.r-bounds.l) - 24; mw > 240 && cw > mw {
		cw = mw
	}
	if mh := int(bounds.b-bounds.t) - 64; mh > 240 && ch > mh {
		ch = mh
	}
	w.SetSize(cw, ch, web.HintFixed)
	dark := int32(1)
	syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute").Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	cb := syscall.NewCallback(func(h, msg, wp, lp, sub, ref uintptr) uintptr {
		if msg == 0x10 && busy.Load() {
			return 0
		}
		r, _, _ := ctl.NewProc("DefSubclassProc").Call(h, msg, wp, lp)
		return r
	})
	ctl.NewProc("SetWindowSubclass").Call(hwnd, cb, 1, 0)
	w.Bind("viewReady", func(k string) {
		if k == cap {
			ready.Store(true)
		}
	})
	w.Bind("beginChoose", func(k string) bool {
		if k != cap || busy.Load() || upgrade {
			return false
		}
		w.Dispatch(func() {
			s, e := browse(hwnd, path)
			answer := obj{}
			if e == nil && s != "" {
				e = validate(s, false, false)
			}
			if e != nil {
				answer["error"] = e.Error()
			} else if s != "" {
				path = s
				answer["path"] = s
			}
			w.Eval("window.flChosen(" + js(answer) + ")")
		})
		return true
	})
	emit := func(n int, label string) {
		w.Dispatch(func() { w.Eval("window.flProgress(" + strconv.Itoa(n) + "," + js(label) + ")") })
	}
	done := func(ok bool, msg string) {
		w.Dispatch(func() {
			completed.Store(ok)
			busy.Store(false)
			w.Eval("window.flComplete(" + js(obj{"ok": ok, "message": msg}) + ")")
		})
	}
	w.Bind("startInstall", func(k string, d, m, r bool) obj {
		if k != cap || completed.Load() || !busy.CompareAndSwap(false, true) {
			return obj{"ok": false, "message": "Действие недоступно."}
		}
		if !preview {
			if e := validate(path, upgrade, true); e != nil {
				busy.Store(false)
				return obj{"ok": false, "message": e.Error()}
			}
		}
		target := path
		go func() {
			if preview {
				for i, x := range []string{"Предпросмотр: проверка папки", "Предпросмотр: копирование", "Предпросмотр: ярлыки"} {
					time.Sleep(350 * time.Millisecond)
					emit([]int{12, 57, 95}[i], x)
				}
				time.Sleep(200 * time.Millisecond)
				done(true, "")
				return
			}
			id := token()
			dir := filepath.Join(os.TempDir(), "Flaryo-Setup-"+id)
			if os.Mkdir(dir, 0700) != nil {
				done(false, "Не удалось подготовить временную папку.")
				return
			}
			defer os.RemoveAll(dir)
			if e := writeRecipe(filepath.Join(dir, "choices.ini"), target, d, m, r && !foreign); e != nil {
				done(false, "Не удалось сохранить параметры.")
				return
			}
			cmd := exec.Command(backend, "/S", "/FLARYOSESSION="+id)
			if e := cmd.Start(); e != nil {
				done(false, "Не удалось запустить установку.")
				return
			}
			wait := make(chan error, 1)
			go func() { wait <- cmd.Wait() }()
			t := time.NewTicker(125 * time.Millisecond)
			defer t.Stop()
			sf := filepath.Join(dir, "status.ini")
			old := -1
			for {
				select {
				case <-t.C:
					n, e := strconv.Atoi(ini(sf, "state", "progress"))
					if e == nil && n > old && n >= 0 && n < 100 {
						old = n
						label := "Копируем файлы программы…"
						if n >= 92 {
							label = "Сохраняем параметры и ярлыки…"
						}
						emit(n, label)
					}
				case e := <-wait:
					ok := e == nil && ini(sf, "state", "done") == "1"
					for _, name := range []string{"Emberlane.exe", "Uninstall.exe"} {
						f, er := os.Stat(filepath.Join(target, name))
						ok = ok && er == nil && f != nil && f.Size() > 0
					}
					if bits, er := os.ReadFile(filepath.Join(target, "Emberlane.Installation")); er != nil || string(bits) != "Emberlane.UserInstall.1" {
						ok = false
					}
					if !ok {
						done(false, "Установка не завершена. Проверьте свободное место, права записи и закройте работающий Flaryo.")
						return
					}
					done(true, "")
					return
				}
			}
		}()
		return obj{"ok": true}
	})
	w.Bind("finish", func(k string, launch bool) {
		if k != cap || busy.Load() {
			return
		}
		if launch && completed.Load() && !preview {
			app := exec.Command(filepath.Join(path, "Emberlane.exe"))
			app.Dir = path
			if app.Start() != nil {
				warn("Не удалось запустить установленный Flaryo.")
			}
		}
		w.Dispatch(func() { w.Terminate() })
	})
	boot := obj{"cap": cap, "path": path, "desktop": desk, "start": menu, "startup": startup, "upgrade": upgrade, "foreignRun": foreign, "preview": preview}
	w.SetHtml(strings.NewReplacer("__NONCE__", token(), "__FONT__", base64.StdEncoding.EncodeToString(font), "__MARK__", base64.StdEncoding.EncodeToString(icon), "__VERSION__", version, "__BOOT__", js(boot)).Replace(html))
	w.Run()
	if !ready.Load() {
		return 90
	}
	if !completed.Load() {
		return 2
	}
	return 0
}

// Commit is a private, non-elevated worker for the genuine NSIS file stage.
func commitPayload(cfg string) int {
	parent, e := parentExe()
	if e != nil || !strings.EqualFold(parent, ini(cfg, "worker", "backend")) {
		return 1
	}
	target := ini(cfg, "worker", "path")
	src := filepath.Join(filepath.Dir(cfg), "files")
	upgrade := ini(cfg, "worker", "upgrade") == "1"
	if e := validate(target, upgrade, true); e != nil {
		return 1
	}
	var entries []payloadFile
	b, e := os.ReadFile(filepath.Join(filepath.Dir(cfg), "payload-manifest.json"))
	if e != nil || json.Unmarshal(b, &entries) != nil || len(entries) == 0 {
		return 1
	}
	for _, f := range entries {
		if len(f.SHA) != 64 || f.Size <= 0 || !safeRel(f.Name) {
			return 1
		}
	}
	entries = append(entries, payloadFile{"Uninstall.exe", "", -1}, payloadFile{"Emberlane.Installation", "", int64(len("Emberlane.UserInstall.1"))})
	sf := ini(cfg, "worker", "status")
	last := 0
	progress := func(n int) {
		if sf != "" && n > last {
			last = n
			kern.NewProc("WritePrivateProfileStringW").Call(uintptr(unsafe.Pointer(u("state"))), uintptr(unsafe.Pointer(u("progress"))), uintptr(unsafe.Pointer(u(strconv.Itoa(n)))), uintptr(unsafe.Pointer(u(sf))))
		}
	}
	if e := transact(src, target, entries, upgrade, progress, os.Rename); e != nil {
		return 1
	}
	return 0
}
