package main

import (
	"errors"
)

func supported123Region(country string) bool {
	switch country {
	case "auto", "de", "nl", "fi", "ca":
		return true
	}
	return false
}
func appearanceValid(theme string) bool {
	switch theme {
	case "system", "light", "dark", "graphite", "fog", "midnight", "terminal":
		return true
	}
	return false
}
func (a *application) overlayWanted() bool {
	if !a.ownership.owns() {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return !a.cfg.BrowserButtonOff
}
func (a *application) presentationAction(req action) error {
	switch req.Op {
	case "themePreview":
		if !appearanceValid(req.Theme) {
			return errors.New("Некорректная тема.")
		}
		a.window.previewTheme(req.Theme)
		return nil
	case "appearance":
		if !appearanceValid(req.Theme) || req.ReduceMotion == nil {
			return errors.New("Выбери тему и настройку анимации.")
		}
		e := a.edit(func(c *Settings) error { c.Theme = req.Theme; c.ReduceMotion = *req.ReduceMotion; return nil })
		if e == nil {
			a.window.setTheme(req.Theme)
		}
		return e
	case "welcomeDone":
		e := a.edit(func(c *Settings) error { c.WelcomeDone = true; return nil })
		if e == nil {
			a.window.setSetupMode(false, a.config().ReduceMotion)
		}
		return e
	case "setupWindow":
		if req.Enabled == nil || !*req.Enabled {
			return errors.New("Для открытия мастера нужен явный выбор")
		}
		a.window.setSetupMode(true, a.config().ReduceMotion)
		return nil
	case "browserButton":
		if req.Enabled == nil {
			return errors.New("Не указано состояние кнопки.")
		}
		return a.edit(func(c *Settings) error { c.BrowserButtonOff = !*req.Enabled; return nil })
	case "startup":
		if req.Enabled == nil {
			return errors.New("Не указано состояние автозапуска.")
		}
		return setStartup(*req.Enabled)
	}
	return errors.New("Неизвестная настройка.")
}
