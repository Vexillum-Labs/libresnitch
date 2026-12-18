package app

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
)

func singletonSocketPath() string {
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = os.TempDir()
	}
	return filepath.Join(dir, fmt.Sprintf("libresnitch-ui-%d.sock", os.Getuid()))
}

// TryActivateExisting checks if another instance is running.
// If so, tells it to show its window and returns true.
func TryActivateExisting() bool {
	conn, err := net.Dial("unix", singletonSocketPath())
	if err != nil {
		return false
	}
	conn.Write([]byte("show"))
	conn.Close()
	return true
}

// ListenSingleton starts a background listener that shows the window
// when another instance tries to start.
func (a *App) ListenSingleton() {
	sockPath := singletonSocketPath()
	os.Remove(sockPath)

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		fmt.Println("[UI] Failed to create singleton socket:", err)
		return
	}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			buf := make([]byte, 64)
			n, _ := conn.Read(buf)
			conn.Close()
			if string(buf[:n]) == "show" && a.ctx != nil {
				a.ShowWindow()
			}
		}
	}()
}

// LoadStartMinimized reads the start_minimized setting before Wails starts.
func LoadStartMinimized() bool {
	data, err := os.ReadFile(settingsPath())
	if err != nil {
		return false
	}
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return false
	}
	v, _ := raw["start_minimized"].(bool)
	return v
}
