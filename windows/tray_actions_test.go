package main

import (
	"strings"
	"testing"
)

func TestTrayActions(t *testing.T) {
	idle := trayItems(false, false, true)
	active := trayItems(true, true, true)
	if len(idle) != 4 || idle[0].id != trayActionOpen || idle[3].id != trayActionQuit ||
		idle[1].id != trayActionConnect || idle[1].label != "Подключить" || active[1].label != "Отключить" ||
		idle[2].checked || !active[2].checked || trayItems(false, false, false)[2].enabled {
		t.Fatal("actions, labels or startup checked state incorrect")
	}
}
func TestTrayStartupCommand(t *testing.T) {
	const path = `C:\Apps\Мои программы\Emberlane.exe`
	c, err := trayStartupCommand(path)
	if err != nil || c != `"C:\Apps\Мои программы\Emberlane.exe"` {
		t.Fatal(c, err)
	}
	for _, bad := range []string{`Emberlane.exe`, `C:Emberlane.exe`, `\\SERVER\share\Emberlane.exe`,
		`C:\X\a.exe" --arg`, `C:\X\a.cmd`, "C:\\X\r\n.exe", `C:\` + strings.Repeat("э", 257) + ".exe"} {
		if _, err = trayStartupCommand(bad); err == nil {
			t.Fatal("Accepted unsafe or unsupported path: ", bad)
		}
	}
}
