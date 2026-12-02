package app

import (
	"context"
	"fmt"
)

type App struct {
	ctx context.Context
}

func NewApp() *App {
	return &App{}
}

func (a *App) Startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) GetVersion() string {
	return "0.1.0-dev"
}

func (a *App) GetDaemonStatus() map[string]any {
	// TODO: Connect to daemon via gRPC
	return map[string]any{
		"running":     false,
		"version":     "unknown",
		"interceptor": "none",
	}
}

func (a *App) GetStatistics() map[string]any {
	// TODO: Fetch from daemon
	return map[string]any{
		"total_connections": 0,
		"allowed":           0,
		"denied":            0,
		"active_rules":      0,
	}
}

func (a *App) GetRules() []map[string]any {
	// TODO: Fetch from daemon
	return []map[string]any{}
}

func (a *App) SubmitVerdict(connectionID uint64, action string, duration string) error {
	// TODO: Send verdict to daemon via gRPC
	fmt.Printf("verdict: conn=%d action=%s duration=%s\n", connectionID, action, duration)
	return nil
}
