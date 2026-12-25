//go:build windows

package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	arKernel      = syscall.NewLazyDLL("kernel32.dll")
	arSysPath     = arSystemPath()
	arUser        = syscall.NewLazyDLL(arSysPath + `\user32.dll`)
	arGDI         = syscall.NewLazyDLL(arSysPath + `\gdi32.dll`)
	arGetTable    = syscall.NewLazyDLL(arSysPath + `\iphlpapi.dll`).NewProc("GetExtendedTcpTable")
	arImageName   = arKernel.NewProc("QueryFullProcessImageNameW")
	arDriveType   = arKernel.NewProc("GetDriveTypeW")
	arExpand      = arKernel.NewProc("ExpandEnvironmentStringsW")
	arEnum        = arUser.NewProc("EnumWindows")
	arVisible     = arUser.NewProc("IsWindowVisible")
	arOwner       = arUser.NewProc("GetWindowThreadProcessId")
	arCOM         = syscall.NewLazyDLL(arSysPath + `\ole32.dll`)
	arShell       = syscall.NewLazyDLL(arSysPath + `\shell32.dll`).NewProc("SHGetFileInfoW")
	arExtractIcon = syscall.NewLazyDLL(arSysPath + `\shell32.dll`).NewProc("ExtractIconExW")
	arIcon        = arUser.NewProc("DrawIconEx")
	arFolder      = syscall.NewLazyDLL(arSysPath + `\shell32.dll`).NewProc("SHGetFolderPathW")
	arDialog      = syscall.NewLazyDLL(arSysPath + `\comdlg32.dll`)
	arEnumThunk   = syscall.NewCallback(arEnumWindow)
)

// Resolve OS DLLs only in the actual Windows system directory, never beside the application.
func arSystemPath() string {
	var path [32768]uint16
	n, _, _ := arKernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)))
	if n == 0 || n >= uintptr(len(path)) {
		panic("GetSystemDirectoryW failed")
	}
	return syscall.UTF16ToString(path[:n])
}

var routeLocalHome struct {
	sync.Once
	path string
}

func routeLocalAppData() string {
	routeLocalHome.Do(func() {
		var b [260]uint16
		hr, _, _ := arFolder.Call(0, 0x1c|0x4000, 0, 0, uintptr(unsafe.Pointer(&b[0]))) // CSIDL_LOCAL_APPDATA | DONT_VERIFY
		if int32(hr) >= 0 {
			p := syscall.UTF16ToString(b[:])
			if p != "" && arLocalNode(p, true) {
				routeLocalHome.path = p
			}
		}
	})
	return routeLocalHome.path
}

func arU(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func arProcessPath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	h, e := syscall.OpenProcess(0x1000, false, pid)
	if e != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	var buf [4096]uint16
	n := uint32(len(buf))
	r, _, _ := arImageName.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 || n == 0 || n >= uint32(len(buf)) {
		return ""
	}
	s := syscall.UTF16ToString(buf[:n])
	if !validRouteAppPath(s) {
		return ""
	}
	return s
}

func arOwnerPath(remote, local string) string { return arProcessPath(arOwnerPID(remote, local)) }

func applicationDirect(remote, local string, exempt []string) bool {
	if len(exempt) == 0 {
		return false
	}
	pid := arOwnerPID(remote, local)
	owner := arProcessPath(pid)
	if owner == "" {
		return false
	}
	discordHome := routeLocalAppData()
	family := discordRouteFamily(owner, discordHome)
	for _, p := range exempt {
		if !validRouteAppPath(p) {
			continue
		}
		if key := faceitProductKey(owner, discordHome); key != "" && key == faceitProductKey(p, discordHome) && arLocalExe(owner) {
			return true
		}
		if root := steamRoot(owner); root != "" && steamRoot(p) == root && arLocalExe(owner) && arLocalExe(root+`\steam.exe`) {
			return true
		}
		if owner == p {
			return true
		}
		if family != "" && family == discordRouteFamily(p, discordHome) && arLocalExe(owner) {
			// An automatic media alias is only valid beside a real main EXE from
			// the same installation. An explicitly selected exact EXE still works.
			if discordMediaPolicy(owner, discordHome, []string{p}, arLocalExe) {
				return true
			}
		}
		// Case-sensitive directories may contain independent MyApp.exe and myapp.exe.
		// If spelling differs, require Windows file identity as well as a case match.
		if strings.EqualFold(owner, p) && arLocalExe(p) && arLocalExe(owner) {
			a, ae := os.Stat(owner)
			b, be := os.Stat(p)
			if ae == nil && be == nil && os.SameFile(a, b) {
				return true
			}
		}
	}
	return bundledRendererDirect(pid, owner, exempt) && arOwnerPID(remote, local) == pid
}

// Alternate TCP media ports are narrower than the generic direct rules:
// match the actual socket owner to the same canonical local Discord channel.
func discordApplicationDirect(remote, local string, exempt []string) bool {
	if len(exempt) == 0 {
		return false
	}
	home := routeLocalAppData()
	owner := arOwnerPath(remote, local)
	return discordMediaPolicy(owner, home, exempt, arLocalExe)
}

// Do not follow registry pointers to network drives, reparse points or resources;
// only extract shell icons from real executables on local fixed/removable volumes.
func arLocalExe(path string) bool {
	if !validRouteAppPath(path) {
		return false
	}
	return arLocalNode(path, false)
}
func arLocalNode(path string, directory bool) bool {
	if len(path) < 4 || !validRouteAppPath(path+".exe") {
		return false
	}
	d, _, _ := arDriveType.Call(uintptr(unsafe.Pointer(arU(path[:3]))))
	if d != 2 && d != 3 && d != 6 {
		return false
	}
	for start := 3; start < len(path); {
		n := strings.IndexByte(path[start:], '\\')
		end := len(path)
		if n >= 0 {
			end = start + n
		}
		attr, e := syscall.GetFileAttributes(arU(path[:end]))
		if e != nil || attr&0x400 != 0 {
			return false
		}
		if end == len(path) {
			return (attr&0x10 != 0) == directory
		}
		if attr&0x10 == 0 {
			return false
		}
		start = end + 1
	}
	return false
}

// Synchronous callback; arCatalog.Lock serializes enumerations. No Go pointer is passed to Windows.
var arWindowPIDs map[uint32]bool

func arEnumWindow(h, arg uintptr) uintptr {
	v, _, _ := arVisible.Call(h)
	if v == 0 {
		return 1
	}
	var pid uint32
	arOwner.Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid != 0 && pid != uint32(os.Getpid()) {
		arWindowPIDs[pid] = true
	}
	return 1
}
func arListRunning(out map[string]RouteApp) {
	pids := map[uint32]bool{}
	arWindowPIDs = pids
	arEnum.Call(arEnumThunk, 0)
	arWindowPIDs = nil
	for pid := range pids {
		p := arProcessPath(pid)
		if !arLocalExe(p) {
			continue
		}
		out[strings.ToLower(p)] = RouteApp{Path: p, Name: appLabel(p), Running: true}
	}
}

func arRegistered(out map[string]RouteApp, root syscall.Handle, wow uint32) {
	var key syscall.Handle
	if syscall.RegOpenKeyEx(root, arU(`SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`), 0, syscall.KEY_READ|wow, &key) != nil {
		return
	}
	defer syscall.RegCloseKey(key)
	// RegEnumKeyEx() requires the caller remain on the opening enumerator thread.
	for i := uint32(0); i < 4096; i++ {
		var name [256]uint16
		n := uint32(len(name))
		err := syscall.RegEnumKeyEx(key, i, &name[0], &n, nil, nil, nil, nil)
		if err != nil {
			if err == syscall.Errno(259) {
				break
			}
			continue
		}
		var sub syscall.Handle
		if syscall.RegOpenKeyEx(key, &name[0], 0, syscall.KEY_READ|wow, &sub) != nil {
			continue
		}
		var typ, nb uint32
		var val [4096]uint16
		nb = uint32(len(val) * 2)
		err = syscall.RegQueryValueEx(sub, nil, nil, &typ, (*byte)(unsafe.Pointer(&val[0])), &nb)
		syscall.RegCloseKey(sub)
		if err != nil || (typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ) || nb > uint32(len(val)*2) || nb%2 != 0 {
			continue
		}
		p := syscall.UTF16ToString(val[:nb/2])
		if typ == syscall.REG_EXPAND_SZ {
			var expanded [4096]uint16
			k, _, _ := arExpand.Call(uintptr(unsafe.Pointer(arU(p))), uintptr(unsafe.Pointer(&expanded[0])), uintptr(len(expanded)))
			if k == 0 || k > uintptr(len(expanded)) {
				continue
			}
			p = syscall.UTF16ToString(expanded[:k])
		}
		p = strings.TrimSpace(p)
		if len(p) >= 2 && p[0] == '"' && p[len(p)-1] == '"' {
			p = p[1 : len(p)-1]
		}
		if _, ok := out[strings.ToLower(p)]; ok || !arLocalExe(p) {
			continue
		}
		out[strings.ToLower(p)] = RouteApp{Path: p, Name: appLabel(p)}
	}
}

// Enumerate normal local executable shortcuts in the two recognized Start Menu
// program locations. Don't launch .lnk, traverse junctions or inspect user storage.
func arMenuApps(out map[string]RouteApp) {
	for _, kind := range []uintptr{2, 0x17} {
		var buf [260]uint16
		r, _, _ := arFolder.Call(0, kind|0x4000, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
		if int32(r) < 0 {
			continue
		}
		root := syscall.UTF16ToString(buf[:])
		if !arLocalNode(root, true) {
			continue
		}
		budget := 4096
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
			if e != nil {
				return nil
			}
			budget--
			if budget < 0 {
				return fs.SkipAll
			}
			if d.IsDir() {
				if !arLocalNode(p, true) {
					return fs.SkipDir
				}
				return nil
			}
			if !strings.EqualFold(filepath.Ext(p), ".lnk") || !arLocalNode(p, false) {
				return nil
			}
			f, e := os.Open(p)
			if e != nil {
				return nil
			}
			b, e := io.ReadAll(io.LimitReader(f, 262145))
			f.Close()
			if e != nil {
				return nil
			}
			target := arLinkTarget(b)
			if target == "" {
				return nil
			}
			k := strings.ToLower(target)
			if !arLocalExe(target) {
				return nil
			}
			app := out[k]
			app.Path = target
			if app.Name == "" || app.Name == appLabel(target) {
				app.Name = strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			}
			out[k] = app
			return nil
		})
	}
}

// Current user's registered install roots (never a directory search across profiles).
func arDiscordApps(out map[string]RouteApp) {
	local := routeLocalAppData()
	if local == "" {
		return
	}
	for _, name := range []string{"Discord", "DiscordCanary", "DiscordPTB", "DiscordDevelopment"} {
		root := filepath.Join(local, name)
		if !arLocalNode(root, true) {
			continue
		}
		dir, err := os.Open(root)
		if err != nil {
			continue
		}
		entries, _ := dir.ReadDir(128)
		dir.Close()
		var best RouteApp
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			p := filepath.Join(root, e.Name(), name+".exe")
			if discordRouteFamily(p, local) == "" || !arLocalExe(p) {
				continue
			}
			a := RouteApp{Path: p, Name: name}
			// Inspect only the bounded, recognized Discord installation layout.
			// This is metadata discovery, not an executable scan of the disk.
			verdir := filepath.Dir(p)
			if h, er := os.Open(verdir); er == nil {
				helpers, _ := h.ReadDir(128)
				h.Close()
				for _, file := range helpers {
					if !file.IsDir() && discordHelperName(strings.ToLower(file.Name())) {
						candidate := filepath.Join(verdir, file.Name())
						if arLocalExe(candidate) {
							out[strings.ToLower(candidate)] = RouteApp{Path: candidate, Name: name}
						}
					}
				}
			}
			mods := filepath.Join(verdir, "modules")
			if arLocalNode(mods, true) {
				if h, er := os.Open(mods); er == nil {
					modules, _ := h.ReadDir(128)
					h.Close()
					for _, module := range modules {
						if !module.IsDir() {
							continue
						}
						v := strings.ToLower(module.Name())
						stem, _, _ := strings.Cut(v, "-")
						if stem != "discord_voice" && stem != "discord_utils" && stem != "discord_hook" && stem != "discord_desktop_core" && stem != "discord_clips" {
							continue
						}
						nested := filepath.Join(mods, module.Name(), stem)
						if !arLocalNode(nested, true) {
							continue
						}
						if n, er := os.Open(nested); er == nil {
							entries, _ := n.ReadDir(64)
							n.Close()
							for _, file := range entries {
								if file.IsDir() {
									continue
								}
								candidate := filepath.Join(nested, file.Name())
								if discordRouteFamily(candidate, local) != "" && arLocalExe(candidate) {
									out[strings.ToLower(candidate)] = RouteApp{Path: candidate, Name: name}
								}
							}
						}
					}
				}
			}
			if best.Path == "" || routeAppPrefer(a, best, true) {
				best = a
			}
		}
		if best.Path != "" {
			k := strings.ToLower(best.Path)
			if _, ok := out[k]; !ok {
				out[k] = best
			}
		}
	}
}

var arCatalog struct {
	sync.Mutex
	stamp, activeStamp     time.Time
	loading, activeLoading bool
	apps, active           map[string]RouteApp
}

func arRefreshInstalled() {
	m := map[string]RouteApp{}
	arMenuApps(m)
	arDiscordApps(m)
	runtime.LockOSThread()
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		for _, view := range []uint32{0x100, 0x200} {
			arRegistered(m, root, view)
		}
	}
	runtime.UnlockOSThread()
	appCatalogMore(m)
	arCatalog.Lock()
	arCatalog.apps = m
	arCatalog.stamp = time.Now()
	arCatalog.loading = false
	arCatalog.Unlock()
}
func arRefreshRunning() {
	m := map[string]RouteApp{}
	arListRunning(m)
	appCatalogMoreRunning(m)
	arCatalog.Lock()
	arCatalog.active = m
	arCatalog.activeStamp = time.Now()
	arCatalog.activeLoading = false
	arCatalog.Unlock()
}

func arCatalogApps() ([]RouteApp, bool) {
	arCatalog.Lock()
	defer arCatalog.Unlock()
	if !arCatalog.loading && (arCatalog.stamp.IsZero() || time.Since(arCatalog.stamp) >= 45*time.Second) {
		arCatalog.loading = true
		go arRefreshInstalled()
	}
	if !arCatalog.activeLoading && (arCatalog.activeStamp.IsZero() || time.Since(arCatalog.activeStamp) >= 6*time.Second) {
		arCatalog.activeLoading = true
		go arRefreshRunning()
	}
	out := make([]RouteApp, 0, len(arCatalog.apps)+len(arCatalog.active))
	for k, a := range arCatalog.active {

		if b, ok := arCatalog.apps[k]; ok && b.Name != "" {
			a.Name = b.Name
		}
		out = append(out, a)
	}
	for k, a := range arCatalog.apps {

		if _, ok := arCatalog.active[k]; !ok {
			out = append(out, a)
		}
	}
	return out, arCatalog.stamp.IsZero() || arCatalog.activeStamp.IsZero()
}

var arIcons struct {
	sync.Mutex
	values  map[string]string
	pending map[string]bool
	missed  map[string]time.Time
}
var arIconSlots = make(chan struct{}, 4)

func arCachedIcon(path string) string {
	arIcons.Lock()
	v, ok := arIcons.values[path]
	arIcons.Unlock()
	if ok {
		return v
	}
	arIconSlots <- struct{}{}
	defer func() { <-arIconSlots }()
	arIcons.Lock()
	v, ok = arIcons.values[path]
	arIcons.Unlock()
	if ok {
		return v
	}
	if arLocalExe(path) {
		f := arCacheFile(path)
		v = arDiskGet(f)
		if v == "" {
			v = arReadIcon(path)
			if v != "" {
				arDiskPut(f, v)
			}
		}
	}
	if v == "" {
		return ""
	} // A stale path or Shell error is not permanent.
	arIcons.Lock()
	if arIcons.values == nil {
		arIcons.values = make(map[string]string)
	} else if len(arIcons.values) >= 300 {
		for k := range arIcons.values {
			delete(arIcons.values, k)
			break
		}
	}
	arIcons.values[path] = v
	arIcons.Unlock()
	return v
}

var arIconQueue = make(chan string, 256)
var arIconStart sync.Once

func iconSnapshot(path string) (string, bool) {
	arIcons.Lock()
	defer arIcons.Unlock()
	if v, ok := arIcons.values[path]; ok {
		return v, false
	}
	if until := arIcons.missed[path]; time.Now().Before(until) {
		return fallbackAppIcon(appLabel(path)), false
	}
	if arIcons.pending[path] {
		return fallbackAppIcon(appLabel(path)), true
	}
	arIconStart.Do(func() {
		for i := 0; i < 4; i++ {
			go func() {
				for next := range arIconQueue {
					value := arCachedIcon(next)
					arIcons.Lock()
					delete(arIcons.pending, next)
					if value == "" {
						if arIcons.missed == nil || len(arIcons.missed) >= 512 {
							arIcons.missed = make(map[string]time.Time)
						}
						arIcons.missed[next] = time.Now().Add(15 * time.Second)
					} else {
						delete(arIcons.missed, next)
					}
					arIcons.Unlock()
				}
			}()
		}
	})
	if arIcons.pending == nil {
		arIcons.pending = make(map[string]bool)
	}
	select {
	case arIconQueue <- path:
		arIcons.pending[path] = true
	default: // Full; give the requested page back immediately and retry later if visible.
	}
	return fallbackAppIcon(appLabel(path)), true
}

func listRouteApps(offset, limit int, saved []string, query string, wantIcons bool) RouteAppPage {
	base, loading := arCatalogApps()
	p := appPagedQuery(base, saved, routeLocalAppData(), query, offset, limit)
	p.Loading = loading
	if !wantIcons {
		// Respond with instantly available cached images or recognizable
		// fallback initials. Do not wait on the Windows Shell.
		arIcons.Lock()
		for i := range p.Apps {
			p.Apps[i].Icon = arIcons.values[p.Apps[i].Path]
			if p.Apps[i].Icon == "" {
				p.Apps[i].Icon = fallbackAppIcon(p.Apps[i].Name)
			}
		}
		arIcons.Unlock()
		return p
	}
	for i := range p.Apps {
		icon, pending := iconSnapshot(p.Apps[i].Path)
		p.Apps[i].Icon = icon
		p.IconsPending = p.IconsPending || pending
	}
	return p
}

type arFileInfo struct {
	Icon    uintptr
	ID      int32
	Attr    uint32
	Display [260]uint16
	Type    [80]uint16
}
type arBitmapInfo struct {
	Size                   uint32
	Width, Height          int32
	Planes, Bits           uint16
	Compression, ImageSize uint32
	Xppm, Yppm             int32
	Used, Important        uint32
}

func arReadIcon(path string) string {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := arCOM.NewProc("CoInitializeEx").Call(0, 2)
	if int32(hr) >= 0 {
		defer arCOM.NewProc("CoUninitialize").Call()
	} else if uint32(hr) != 0x80010106 {
		return ""
	}
	var fi arFileInfo
	// Try the executable's own resource before invoking Shell COM/icon providers.
	arExtractIcon.Call(uintptr(unsafe.Pointer(arU(path))), 0, uintptr(unsafe.Pointer(&fi.Icon)), 0, 1)
	var shell uintptr = 1
	if fi.Icon == 0 {
		shell, _, _ = arShell.Call(uintptr(unsafe.Pointer(arU(path))), 0, uintptr(unsafe.Pointer(&fi)), unsafe.Sizeof(fi), 0x100)
	} // shell metadata/native package icon fallback
	if shell == 0 || fi.Icon == 0 {
		if fi.Icon != 0 {
			arUser.NewProc("DestroyIcon").Call(fi.Icon)
			fi.Icon = 0
		}
		// Read the first icon from the already validated local executable if Explorer
		// cannot supply an icon. Do not use registry-provided DLLs or launch anything.
		arExtractIcon.Call(uintptr(unsafe.Pointer(arU(path))), 0, uintptr(unsafe.Pointer(&fi.Icon)), 0, 1)
		if fi.Icon == 0 {
			return ""
		}
	}
	defer arUser.NewProc("DestroyIcon").Call(fi.Icon)
	dc, _, _ := arGDI.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return ""
	}
	defer arGDI.NewProc("DeleteDC").Call(dc)
	const side = 32
	bi := arBitmapInfo{Width: side, Height: -side, Planes: 1, Bits: 32}
	bi.Size = uint32(unsafe.Sizeof(bi))
	var pixels unsafe.Pointer
	bmp, _, _ := arGDI.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bmp == 0 || pixels == nil {
		return ""
	}
	defer arGDI.NewProc("DeleteObject").Call(bmp)
	prev, _, _ := arGDI.NewProc("SelectObject").Call(dc, bmp)
	if prev == 0 || prev == ^uintptr(0) {
		return ""
	}
	defer arGDI.NewProc("SelectObject").Call(dc, prev)
	pix := unsafe.Slice((*byte)(pixels), side*side*4)
	draw := func(bg byte) bool {
		for i := range pix {
			pix[i] = bg
		}
		ok, _, _ := arIcon.Call(dc, 0, 0, fi.Icon, side, side, 0, 0, 3)
		arGDI.NewProc("GdiFlush").Call()
		return ok != 0
	}
	if !draw(0) {
		return ""
	}
	black := append([]byte(nil), pix...)
	if !draw(255) {
		return ""
	}
	img := image.NewRGBA(image.Rect(0, 0, side, side)) // black composite equals premultiplied RGB.
	for i := 0; i < len(pix); i += 4 {
		d := 0
		for k := 0; k < 3; k++ {
			dd := int(pix[i+k]) - int(black[i+k])
			if dd > d {
				d = dd
			}
		}
		alpha := byte(255 - d)
		img.Pix[i] = min(black[i+2], alpha)
		img.Pix[i+1] = min(black[i+1], alpha)
		img.Pix[i+2] = min(black[i], alpha)
		img.Pix[i+3] = alpha
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

type arOpenFileName struct {
	Size                   uint32
	Owner, Instance        uintptr
	Filter, CustomFilter   *uint16
	MaxCustom, FilterIndex uint32
	File                   *uint16
	MaxFile                uint32
	FileTitle              *uint16
	MaxTitle               uint32
	InitialDir, Title      *uint16
	Flags                  uint32
	FileOffset, FileExt    uint16
	DefExt                 *uint16
	CustData, Hook         uintptr
	Template               *uint16
	Reserved               uintptr
	Reserved32, FlagsEx    uint32
}

var arPicker sync.Mutex

func pickRouteApp() (RouteApp, error) {
	if !arPicker.TryLock() {
		return RouteApp{}, errors.New("Окно выбора программы уже открыто.")
	}
	defer arPicker.Unlock()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var file [4096]uint16
	filter := append([]uint16{}, syscall.StringToUTF16("Программы Windows (*.exe)")...)
	filter = append(filter, syscall.StringToUTF16("*.exe")...)
	filter = append(filter, 0)
	fg, _, _ := arUser.NewProc("GetForegroundWindow").Call()
	// Use only this app's own top-level window as parent; never disable the browser or another user's window.
	if fg != 0 {
		var pid uint32
		arOwner.Call(fg, uintptr(unsafe.Pointer(&pid)))
		if pid != uint32(os.Getpid()) {
			fg = 0
		}
	}
	q := arOpenFileName{Owner: fg, Filter: &filter[0], FilterIndex: 1, File: &file[0], MaxFile: uint32(len(file)), Title: arU("Добавить программу в маршруты Flaryo"), Flags: 0x8 | 0x800 | 0x1000 | 0x80000 | 0x02000000, DefExt: arU("exe")}
	q.Size = uint32(unsafe.Sizeof(q))
	ok, _, _ := arDialog.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&q)))
	if ok == 0 {
		code, _, _ := arDialog.NewProc("CommDlgExtendedError").Call()
		if code == 0 {
			return RouteApp{}, nil
		}
		return RouteApp{}, errors.New("Системное окно выбора программы недоступно.")
	}
	p := syscall.UTF16ToString(file[:])
	if !arLocalExe(p) {
		return RouteApp{}, errors.New("Выбери обычный файл .exe на локальном диске, а не ярлык или сетевой путь.")
	}
	return RouteApp{Path: p, Name: appLabel(p), Icon: arCachedIcon(p)}, nil
}

func checkSetupApps(paths []string) bool {
	if len(paths) == 0 {
		return true
	}
	rows, _ := arCatalogApps()
	known := make(map[string]bool, len(rows))
	for _, row := range rows {
		known[strings.ToLower(row.Path)] = true
	}
	for _, p := range paths {
		if !known[strings.ToLower(p)] || !arLocalExe(p) {
			return false
		}
	}
	return true
}
