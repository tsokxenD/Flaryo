package main

import (
	"encoding/binary"
	"net/netip"
	"strings"
	"testing"
)

func TestRouteAppPathAndNames(t *testing.T) {
	valid := []string{`C:\Program Files\Game\GAME.EXE`, `d:\Папка\Моя игра.exe`, `E:\a.exe`}
	for _, p := range valid {
		if !validRouteAppPath(p) {
			t.Errorf("rejected %q", p)
		}
	}
	for _, p := range []string{`\\host\share\app.exe`, `\\?\GLOBALROOT\foo.exe`, `exe`, `C:game.exe`, `D:\bin\..\app.exe`, `D:\AUX.log\x.exe`, `D:\CONIN$.exe`, `D:\COM1.exe`, `D:\hi.exe:alt.exe`, `D:\hi.exe -a`, `D:\a\*.exe`, `D:\dir.\y.exe`, `D:\dir \x.exe`, `D:\\x.exe`, `D:\x.cmd`, "D:\\x\x00.exe"} {
		if validRouteAppPath(p) {
			t.Errorf("accepted %q", p)
		}
	}
	if appLabel(valid[1]) != "Моя игра" {
		t.Fatal(appLabel(valid[1]))
	}
}
func TestRouteAppClientTuple(t *testing.T) {
	c, s := netip.MustParseAddrPort("127.0.0.1:51123"), netip.MustParseAddrPort("127.0.0.1:54321")
	row := func(a, b netip.AddrPort, pid, state uint32) []byte {
		t := make([]byte, 24)
		binary.LittleEndian.PutUint32(t, state)
		v := a.Addr().As4()
		copy(t[4:8], v[:])
		binary.BigEndian.PutUint16(t[8:10], a.Port())
		v = b.Addr().As4()
		copy(t[12:16], v[:])
		binary.BigEndian.PutUint16(t[16:18], b.Port())
		binary.LittleEndian.PutUint32(t[20:], pid)
		return t
	}
	table := func(rows ...[]byte) []byte {
		v := make([]byte, 4)
		binary.LittleEndian.PutUint32(v, uint32(len(rows)))
		for _, r := range rows {
			v = append(v, r...)
		}
		return v
	}
	// Wrong side of same connection; same client port with a different server;
	// closed stale socket with the same tuple; and the correct endpoint.
	raw := table(row(s, c, 12, 5), row(c, netip.MustParseAddrPort("127.0.0.1:54320"), 99, 5), row(c, s, 445, 11), row(c, s, 334, 5))
	if got := appClientPID(raw, c, s); got != 334 {
		t.Fatalf("got %d", got)
	}
	bad := [][]byte{nil, raw[:3], raw[:len(raw)-1], table(row(s, c, 12, 5)), table(row(c, s, 44, 5), row(c, s, 77, 5)), table(row(c, s, 0, 5)), {255, 255, 255, 255}}
	for _, v := range bad {
		if got := appClientPID(v, c, s); got != 0 {
			t.Fatalf("unexpected bypass: %d", got)
		}
	}
	if appClientPID(raw, netip.MustParseAddrPort("192.0.2.3:51123"), s) != 0 || appClientPID(raw, c, c) != 0 || appClientPID(raw, netip.AddrPort{}, s) != 0 {
		t.Fatal("invalid endpoints accepted")
	}
}
func TestRouteAppPaging(t *testing.T) {
	src := []RouteApp{{Path: `C:\b.exe`, Name: "B", Running: true}, {Path: `C:\a.exe`, Name: "A"}, {Path: `C:\z.exe`, Name: "Z"}}
	p := appPaged(src, []string{`C:\z.exe`, `C:\X.exe`, `C:\x.exe`, `..\x.exe`}, 0, 2)
	if p.Total != 4 || len(p.Apps) != 2 || !strings.EqualFold(p.Apps[0].Path, `C:\X.exe`) || p.Apps[1].Name != "Z" {
		t.Fatal(p)
	}
	q := appPaged(src, nil, 25, 1)
	if q.Apps == nil || q.Total != 3 || len(q.Apps) != 0 {
		t.Fatal(q)
	}
	if appPaged(src, nil, -1, 1).Apps[0].Path != `C:\b.exe` {
		t.Fatal("running app not preferred")
	}
}

func TestRouteAppShortcutTargets(t *testing.T) {
	makeLink := func(path, suffix string, wide bool) []byte {
		block := make([]byte, 36)
		binary.LittleEndian.PutUint32(block[4:8], 36)
		binary.LittleEndian.PutUint32(block[8:], 1)
		put := func(s string, off int) {
			binary.LittleEndian.PutUint32(block[off:], uint32(len(block)))
			if wide {
				for _, r := range s {
					block = binary.LittleEndian.AppendUint16(block, uint16(r))
				}
				block = append(block, 0, 0)
			} else {
				block = append(block, []byte(s)...)
				block = append(block, 0)
			}
		}
		if wide {
			put(path, 28)
			put(suffix, 32)
		} else {
			put(path, 16)
			put(suffix, 24)
		}
		binary.LittleEndian.PutUint32(block, uint32(len(block)))
		header := make([]byte, 76)
		binary.LittleEndian.PutUint32(header, 76)
		copy(header[4:], []byte{1, 20, 2, 0, 0, 0, 0, 0, 0xc0, 0, 0, 0, 0, 0, 0, 0x46})
		binary.LittleEndian.PutUint32(header[20:], 2)
		return append(header, block...)
	}
	for _, tc := range []struct {
		p, s, want string
		wide       bool
	}{{`C:\Apps\game.exe`, "", `C:\Apps\game.exe`, false}, {`C:\Игры`, "Ёж.exe", `C:\Игры\Ёж.exe`, true}, {`\\srv\share\remote.exe`, "", "", false}, {`C:\Games`, `..\escape.exe`, "", false}, {`C:\\game.exe`, "", "", false}} {
		if got := arLinkTarget(makeLink(tc.p, tc.s, tc.wide)); got != tc.want {
			t.Errorf("shortcut got %q want %q", got, tc.want)
		}
	}
	b := makeLink(`D:\game.exe`, "", false)
	for i := range b {
		if v := arLinkTarget(b[:i]); v != "" {
			t.Fatalf("accepted truncated link: %d", i)
		}
	}
	b[20] = 0x22
	if arLinkTarget(b) != "" {
		t.Error("shortcut with arguments was presented as game executable")
	}
	b[20] = 2
	b[76+16] = 255
	if arLinkTarget(b) != "" {
		t.Error("bad data offset")
	}
}
func FuzzRouteAppShortcut(f *testing.F) {
	f.Add([]byte{})
	f.Add(make([]byte, 130))
	f.Fuzz(func(t *testing.T, b []byte) {
		got := arLinkTarget(b)
		if got != "" && !validRouteAppPath(got) {
			t.Fatalf("unexpected path %q", got)
		}
	})
}
