//go:build windows

package main

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
)

const acUninstall = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`

// Read bounded local registration metadata, never the command that an entry
// would execute. In particular UninstallString/QuietUninstallString are not read.
func acRegistryString(k syscall.Handle, name string) (string, uint32) {
	var v [4096]uint16
	var typ uint32
	nb := uint32(len(v) * 2)
	if syscall.RegQueryValueEx(k, arU(name), nil, &typ, (*byte)(unsafe.Pointer(&v[0])), &nb) != nil ||
		(typ != syscall.REG_SZ && typ != syscall.REG_EXPAND_SZ) || nb > uint32(len(v)*2) || nb%2 != 0 || nb == 0 {
		return "", 0
	}
	words := v[:nb/2]
	// A terminator is optional in the registry; embedded NUL content is not.
	for i, c := range words {
		if c == 0 {
			if i != len(words)-1 {
				return "", 0
			}
			words = words[:i]
			break
		}
	}
	return syscall.UTF16ToString(words), typ
}
func acDword(k syscall.Handle, name string) uint32 {
	var v, typ uint32
	n := uint32(unsafe.Sizeof(v))
	if syscall.RegQueryValueEx(k, arU(name), nil, &typ, (*byte)(unsafe.Pointer(&v)), &n) != nil ||
		typ != syscall.REG_DWORD || n != uint32(unsafe.Sizeof(v)) {
		return 0
	}
	return v
}

// DisplayIcon is an explicit path, optionally quoted and followed by a numeric
// resource index. We use only the executable path; no DLL/ICO/URL/launchers.
func acDisplayExe(raw string) string {
	if len(raw) > 4096 || strings.IndexFunc(raw, unicode.IsControl) >= 0 {
		return ""
	}
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var path, index string
	indexed := false
	if s[0] == '"' {
		n := strings.IndexByte(s[1:], '"')
		if n < 0 {
			return ""
		}
		path = s[1 : n+1]
		tail := strings.TrimSpace(s[n+2:])
		if tail != "" {
			if tail[0] != ',' {
				return ""
			}
			index, indexed = tail[1:], true
		}
	} else if n := strings.LastIndexByte(s, ','); n >= 0 && strings.HasSuffix(strings.ToLower(strings.TrimSpace(s[:n])), ".exe") {
		path, index, indexed = strings.TrimSpace(s[:n]), s[n+1:], true
	} else {
		path = s
	}
	if indexed {
		i := strings.TrimSpace(index)
		if len(i) == 0 || len(i) > 11 {
			return ""
		}
		if _, err := strconv.ParseInt(i, 10, 32); err != nil {
			return ""
		}
	}
	if !validRouteAppPath(path) || acHelper(appLabel(path)) {
		return ""
	}
	return path
}
func acDisplayName(s string) string {
	v := strings.TrimSpace(s)
	if v == "" || len(v) > 384 || strings.HasPrefix(v, "@") ||
		strings.IndexFunc(v, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) }) >= 0 {
		return ""
	}
	return v
}
func acHelper(s string) bool {
	n := strings.TrimSuffix(strings.ToLower(s), ".exe")
	switch n {
	case "emberlane", "tor", "lyrebird", "msedgewebview2", "steamwebhelper", "elevation_service", "crashpad_handler",
		"crashreporter", "crashreportclient", "werfault", "wermgr", "conhost", "openconsole", "dllhost", "rundll32",
		"taskhostw", "runtimebroker", "backgroundtaskhost", "svchost", "sihost", "searchhost",
		"searchapp", "startmenuexperiencehost", "shellexperiencehost", "textinputhost", "widgets",
		"smartscreen", "securityhealthsystray", "ctfmon", "explorer", "msiexec", "setup", "update",
		"updater", "uninstall", "uninst", "unins":
		return true
	}
	return strings.HasPrefix(n, "unins0") || strings.HasSuffix(n, "_uninstall")
}

func acUninstallEntry(k syscall.Handle) (path, name string) {
	if acDword(k, "SystemComponent") != 0 {
		return "", ""
	}
	if parent, _ := acRegistryString(k, "ParentKeyName"); parent != "" {
		return "", ""
	}
	nameRaw, _ := acRegistryString(k, "DisplayName")
	name = acDisplayName(nameRaw)
	if name == "" {
		return "", ""
	}
	p, typ := acRegistryString(k, "DisplayIcon")
	if typ == syscall.REG_EXPAND_SZ {
		var v [4096]uint16
		n, _, _ := arExpand.Call(uintptr(unsafe.Pointer(arU(p))), uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)))
		if n == 0 || n > uintptr(len(v)) {
			return "", ""
		}
		p = syscall.UTF16ToString(v[:n])
	}
	return acDisplayExe(p), name
}

func acMergeInstalled(out map[string]RouteApp, path, name string) {
	key := strings.ToLower(path)
	a := out[key]
	if a.Path == "" {
		a.Path = path
	}
	if a.Name == "" || a.Name == appLabel(a.Path) {
		a.Name = name
	}
	out[key] = a
}

// appCatalogMore is called only by the background installed-app catalog scan.
func appCatalogMore(out map[string]RouteApp) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	setupKnownPrograms(out)
	volumeChecks := 384
	for _, root := range []syscall.Handle{syscall.HKEY_CURRENT_USER, syscall.HKEY_LOCAL_MACHINE} {
		for _, view := range []uint32{0x100, 0x200} {
			var k syscall.Handle
			if syscall.RegOpenKeyEx(root, arU(acUninstall), 0, syscall.KEY_READ|view, &k) != nil {
				continue
			}
			for i := uint32(0); i < 1024 && volumeChecks > 0; i++ {
				var field [256]uint16
				n := uint32(len(field))
				e := syscall.RegEnumKeyEx(k, i, &field[0], &n, nil, nil, nil, nil)
				if e == syscall.Errno(259) {
					break // ERROR_NO_MORE_ITEMS
				}
				if e != nil {
					continue
				}
				var sub syscall.Handle
				if syscall.RegOpenKeyEx(k, &field[0], 0, syscall.KEY_READ|view, &sub) != nil {
					continue
				}
				p, name := acUninstallEntry(sub)
				syscall.RegCloseKey(sub)
				if p != "" {
					key := strings.ToLower(p)
					if prior, ok := out[key]; !ok || prior.Path != p {
						volumeChecks--
						if !arLocalExe(p) {
							continue
						}
					}
					acMergeInstalled(out, p, name)
				}
			}
			syscall.RegCloseKey(k)
			if volumeChecks == 0 {
				return
			}
		}
	}
}
func acSession(t windows.Token) (uint32, error) {
	var session, size uint32
	err := windows.GetTokenInformation(t, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), 4, &size)
	return session, err
}

func acReadableProcess(p windows.Handle, entry string, owner *windows.SID, session uint32) string {
	var auth windows.Token
	if windows.OpenProcessToken(p, windows.TOKEN_QUERY, &auth) != nil {
		return ""
	}
	defer auth.Close()
	sess, err := acSession(auth)
	if err != nil || sess != session {
		return ""
	}
	user, err := auth.GetTokenUser()
	if err != nil || user.User.Sid == nil || !user.User.Sid.Equals(owner) {
		return ""
	}
	var buf [4096]uint16
	n := uint32(len(buf))
	ret, _, _ := arImageName.Call(uintptr(p), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ret == 0 || n == 0 || n >= uint32(len(buf)) {
		return ""
	}
	path := syscall.UTF16ToString(buf[:n])
	if !validRouteAppPath(path) || !strings.EqualFold(appLabel(path)+".exe", entry) || acHelper(entry) {
		return ""
	}
	return path
}

func acDesktopPath(windowsRoot, path string) bool {
	root := strings.ToLower(strings.TrimRight(windowsRoot, `\`))
	p := strings.ToLower(path)
	if root == "" || !strings.HasPrefix(p, root+`\`) {
		return true
	}
	switch strings.ToLower(appLabel(path)) {
	case "notepad", "mspaint", "calc", "write", "wordpad", "cmd", "powershell", "snippingtool",
		"mstsc", "charmap", "magnify", "osk", "narrator", "soundrecorder", "taskmgr", "regedit":
		return true
	default:
		return false
	}
}

// Include desktop programs without a visible window (e.g. tray tools), but
// never disclose process data from another Windows user or session. "Running"
// remains the visible-window label and is set by the existing foreground list.
func appCatalogMoreRunning(out map[string]RouteApp) {
	token := windows.GetCurrentProcessToken()
	owner, err := token.GetTokenUser()
	if err != nil || owner.User.Sid == nil {
		return
	}
	session, err := acSession(token)
	if err != nil || session == 0 {
		return
	}
	winRoot, err := windows.GetWindowsDirectory()
	if err != nil || winRoot == "" {
		return
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snapshot)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	err = windows.Process32First(snapshot, &e)
	checks, added := 0, 0
	for n := 0; err == nil && n < 4096 && checks < 320 && added < 120; n++ {
		func() {
			pid := e.ProcessID
			if pid == 0 || pid == uint32(os.Getpid()) {
				return
			}
			entry := windows.UTF16ToString(e.ExeFile[:])
			if !strings.HasSuffix(strings.ToLower(entry), ".exe") || acHelper(entry) {
				return
			}
			var procSession uint32
			if windows.ProcessIdToSessionId(pid, &procSession) != nil || procSession != session {
				return
			}
			checks++
			proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
			if err != nil {
				return
			}
			p := acReadableProcess(proc, entry, owner.User.Sid, session)
			windows.CloseHandle(proc)
			if p == "" || !acDesktopPath(winRoot, p) {
				return
			}
			key := strings.ToLower(p)
			if _, ok := out[key]; !ok && arLocalExe(p) {
				out[key] = RouteApp{Path: p, Name: appLabel(p)}
				added++
			}
		}()
		err = windows.Process32Next(snapshot, &e)
	}
}
