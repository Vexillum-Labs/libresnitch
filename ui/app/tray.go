package app

import (
	"fmt"
	"os"
	"time"

	"fyne.io/systray"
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

func (a *App) StartSystray(icon []byte) {
	go systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTitle("LibreSnitch")
		systray.SetTooltip("LibreSnitch — Application Firewall")

		mShow := systray.AddMenuItem("Show Window", "Open the LibreSnitch window")
		systray.AddSeparator()
		mPause := systray.AddMenuItem("Pause Firewall", "Allow all traffic")
		mResume := systray.AddMenuItem("Resume Firewall", "Resume filtering")
		mResume.Hide()
		systray.AddSeparator()
		mStatus := systray.AddMenuItem("Status: starting...", "")
		mStatus.Disable()
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit", "Stop the UI")

		go func() {
			ticker := time.NewTicker(3 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				a.updateTrayStatus(mStatus, mPause, mResume)
			}
		}()

		for {
			select {
			case <-mShow.ClickedCh:
				a.ShowWindow()
			case <-mPause.ClickedCh:
				a.SetPaused(true)
				mPause.Hide()
				mResume.Show()
				systray.SetTooltip("LibreSnitch — Paused")
			case <-mResume.ClickedCh:
				a.SetPaused(false)
				mResume.Hide()
				mPause.Show()
				systray.SetTooltip("LibreSnitch — Active")
			case <-mQuit.ClickedCh:
				systray.Quit()
				os.Exit(0)
			}
		}
	}, func() {})
}

func (a *App) updateTrayStatus(mStatus, mPause, mResume *systray.MenuItem) {
	if !a.IsConnected() {
		mStatus.SetTitle("Daemon: disconnected")
		systray.SetTooltip("LibreSnitch — Disconnected")
		return
	}

	status := a.GetDaemonStatus()
	total, _ := status["total"].(uint64)
	allowed, _ := status["allowed"].(uint64)
	denied, _ := status["denied"].(uint64)

	paused := a.GetPaused()
	if paused {
		mPause.Hide()
		mResume.Show()
		systray.SetTooltip("LibreSnitch — Paused")
	} else {
		mResume.Hide()
		mPause.Show()
		systray.SetTooltip("LibreSnitch — Active")
	}

	mStatus.SetTitle(fmt.Sprintf("Connections: %d | Allowed: %d | Blocked: %d",
		total, allowed, denied))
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
	systray.Quit()
	os.Exit(0)
}

func (a *App) GetStatusText() string {
	if !a.IsConnected() {
		return "LibreSnitch — Disconnected"
	}
	if a.GetPaused() {
		return "LibreSnitch — Paused"
	}
	return "LibreSnitch — Active"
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
