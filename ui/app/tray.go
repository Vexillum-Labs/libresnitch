package app

import (
	"fmt"
	"os"
	"sync"
	"time"

	"fyne.io/systray"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const sparkLen = 10

var sparkBlocks = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

type trayHistory struct {
	mu      sync.Mutex
	allowed [sparkLen]uint64
	denied  [sparkLen]uint64
	pos     int
	prevA   uint64
	prevD   uint64
	filled  bool
}

func (h *trayHistory) record(allowed, denied uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.prevA > 0 || h.prevD > 0 {
		da := allowed - h.prevA
		dd := denied - h.prevD
		h.allowed[h.pos] = da
		h.denied[h.pos] = dd
		h.pos = (h.pos + 1) % sparkLen
		if h.pos == 0 {
			h.filled = true
		}
	}
	h.prevA = allowed
	h.prevD = denied
}

func flatSpark() string {
	r := make([]rune, sparkLen)
	for i := range r {
		r[i] = sparkBlocks[0]
	}
	return string(r)
}

func (h *trayHistory) spark(data *[sparkLen]uint64) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := sparkLen
	if !h.filled {
		n = h.pos
	}
	if n == 0 {
		return flatSpark()
	}
	var max uint64
	vals := make([]uint64, n)
	for i := 0; i < n; i++ {
		idx := (h.pos - n + i + sparkLen) % sparkLen
		vals[i] = data[idx]
		if data[idx] > max {
			max = data[idx]
		}
	}
	if max == 0 {
		max = 1
	}
	runes := make([]rune, sparkLen)
	pad := sparkLen - n
	for i := 0; i < pad; i++ {
		runes[i] = sparkBlocks[0]
	}
	for i, v := range vals {
		level := int(v * uint64(len(sparkBlocks)-1) / max)
		runes[pad+i] = sparkBlocks[level]
	}
	return string(runes)
}

func (a *App) SetupTray() {
	runtime.WindowSetDarkTheme(a.ctx)

	runtime.EventsOn(a.ctx, "window:close", func(data ...any) {
		runtime.WindowHide(a.ctx)
	})
}

func (a *App) StartSystray(icon []byte) {
	go systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTitle("")
		systray.SetTooltip("LibreSnitch — Application Firewall")

		systray.SetOnTapped(func() {
			a.ShowWindow()
		})

		hist := &trayHistory{}

		mShow := systray.AddMenuItem("Show Dashboard", "Open the LibreSnitch window")
		systray.AddSeparator()

		mState := systray.AddMenuItem("Status: Starting...", "")
		mState.Disable()
		mUptime := systray.AddMenuItem("    Uptime: —", "")
		mUptime.Disable()
		systray.AddSeparator()

		mConns := systray.AddMenuItem("Connections: —", "")
		mConns.Disable()
		flat := flatSpark()
		mAllowedSpark := systray.AddMenuItem(fmt.Sprintf("    Allowed: 0  %s", flat), "")
		mAllowedSpark.Disable()
		mDeniedSpark := systray.AddMenuItem(fmt.Sprintf("    Blocked: 0  %s", flat), "")
		mDeniedSpark.Disable()

		systray.AddSeparator()
		mPause := systray.AddMenuItem("Pause", "Pause filtering")
		mResume := systray.AddMenuItem("Start", "Resume filtering")
		mResume.Hide()
		systray.AddSeparator()
		mQuit := systray.AddMenuItem("Quit", "Stop LibreSnitch")

		go func() {
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for range ticker.C {
				a.updateTrayStatus(hist, mState, mUptime, mConns, mAllowedSpark, mDeniedSpark, mPause, mResume)
			}
		}()

		go func() {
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
		}()
	}, func() {})
}

func (a *App) updateTrayStatus(hist *trayHistory, mState, mUptime, mConns, mAllowedSpark, mDeniedSpark, mPause, mResume *systray.MenuItem) {
	if !a.IsConnected() {
		mState.SetTitle("Status: Disconnected")
		mUptime.SetTitle("    Uptime: —")
		mConns.SetTitle("Connections: —")
		mAllowedSpark.SetTitle("    ✓ Allowed: —")
		mDeniedSpark.SetTitle("    ✗ Blocked: —")
		systray.SetTooltip("LibreSnitch — Disconnected")
		return
	}

	status := a.GetDaemonStatus()
	total, _ := status["total"].(uint64)
	allowed, _ := status["allowed"].(uint64)
	denied, _ := status["denied"].(uint64)
	var uptimeSec uint64
	switch v := status["uptime"].(type) {
	case float64:
		uptimeSec = uint64(v)
	case uint64:
		uptimeSec = v
	}

	hist.record(allowed, denied)

	paused := a.GetPaused()
	if paused {
		mState.SetTitle("Status: Paused")
		mPause.Hide()
		mResume.Show()
		systray.SetTooltip("LibreSnitch — Paused")
	} else {
		mState.SetTitle("Status: Active")
		mResume.Hide()
		mPause.Show()
		systray.SetTooltip("LibreSnitch — Active")
	}

	mUptime.SetTitle(fmt.Sprintf("    Uptime: %s", formatUptime(uptimeSec)))
	mConns.SetTitle(fmt.Sprintf("Connections: %d", total))

	aSpark := hist.spark(&hist.allowed)
	dSpark := hist.spark(&hist.denied)
	mAllowedSpark.SetTitle(fmt.Sprintf("    Allowed: %d  %s", allowed, aSpark))
	mDeniedSpark.SetTitle(fmt.Sprintf("    Blocked: %d  %s", denied, dSpark))
}

func formatUptime(seconds uint64) string {
	h := seconds / 3600
	m := (seconds % 3600) / 60
	s := seconds % 60
	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func (a *App) ShowWindow() {
	a.mu.Lock()
	wasPromptOnly := a.promptOnly
	a.promptOnly = false
	a.windowVisible = true
	w, h := a.savedW, a.savedH
	a.mu.Unlock()
	if wasPromptOnly {
		runtime.WindowSetSize(a.ctx, w, h)
		runtime.WindowCenter(a.ctx)
	}
	runtime.WindowShow(a.ctx)
	runtime.WindowSetAlwaysOnTop(a.ctx, true)
	runtime.WindowSetAlwaysOnTop(a.ctx, false)
}

func (a *App) HideWindow() {
	a.mu.Lock()
	a.windowVisible = false
	a.mu.Unlock()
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
