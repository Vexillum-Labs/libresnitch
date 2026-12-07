package app

import (
	"fmt"
	"os"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (a *App) SetupTray() {
	runtime.WindowSetDarkTheme(a.ctx)

	runtime.EventsOn(a.ctx, "window:close", func(data ...interface{}) {
		runtime.WindowHide(a.ctx)
	})
}

func (a *App) ShowWindow() {
	runtime.WindowShow(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

func (a *App) HideWindow() {
	runtime.WindowHide(a.ctx)
}

func (a *App) Quit() {
	os.Exit(0)
}

func (a *App) GetStatusText() string {
	if !a.IsConnected() {
		return "LibreSnitch — Disconnected"
	}
	if a.GetPaused() {
		return "LibreSnitch — Paused"
	}
	return fmt.Sprintf("LibreSnitch — Active")
}

func (a *App) BuildMenu() *menu.Menu {
	appMenu := menu.NewMenu()

	fileMenu := appMenu.AddSubmenu("File")
	fileMenu.AddText("Show Window", keys.CmdOrCtrl("w"), func(cd *menu.CallbackData) {
		a.ShowWindow()
	})
	fileMenu.AddSeparator()
	fileMenu.AddText("Quit", keys.CmdOrCtrl("q"), func(cd *menu.CallbackData) {
		a.Quit()
	})

	controlMenu := appMenu.AddSubmenu("Controls")
	controlMenu.AddText("Pause Firewall", keys.CmdOrCtrl("p"), func(cd *menu.CallbackData) {
		a.SetPaused(true)
	})
	controlMenu.AddText("Resume Firewall", keys.Combo("p", keys.ShiftKey, keys.CmdOrCtrlKey), func(cd *menu.CallbackData) {
		a.SetPaused(false)
	})

	return appMenu
}
