package main

// Only launch/quit dismiss the personal tray panel. The order matters: an
// opening dashboard must not fight its own popup for activation.
func trPanelAction(id uintptr, toggle, startup, close, show, quit func()) {
	switch id {
	case trayActionConnect:
		if toggle != nil {
			toggle()
		}
	case trayActionStartup:
		if startup != nil {
			startup()
		}
	case trayActionOpen, trayActionQuit:
		if close != nil {
			close()
		}
		if id == trayActionOpen && show != nil {
			show()
		}
		if id == trayActionQuit && quit != nil {
			quit()
		}
	}
}
func trPanelConnection(connected, pending, wasConnected bool) string {
	if pending && wasConnected {
		return "Отключение…"
	}
	if pending {
		return "Подключение…"
	}
	if connected {
		return "Отключить"
	}
	return "Подключить"
}
func trPanelShouldDismiss(msg uint32, w uintptr) bool {
	return msg == 0x10 || msg == 0x1f || (msg == 0x1c && w == 0) || (msg == 6 && w&0xffff == 0)
}

// Source of truth is the readback from the existing settings API, not the
// previous frame or the success of the write alone.
func trApplyStartup(previous bool, read func() (bool, error), set func(bool) error) (bool, error) {
	actual, e := read()
	if e != nil {
		return previous, e
	}
	writeErr := set(!actual)
	actual, e = read()
	if e != nil {
		return previous, e
	}
	return actual, writeErr
}
