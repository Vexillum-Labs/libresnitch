package app

import (
	"fmt"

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

func (a *App) GetStatusText() string {
	if !a.IsConnected() {
		return "LibreSnitch — Disconnected"
	}
	return fmt.Sprintf("LibreSnitch — Connected")
}
