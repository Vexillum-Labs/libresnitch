package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Vexillum-Labs/libresnitch/ui/app"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed appicon.png
var appIcon []byte

//go:embed trayicon.png
var trayIcon []byte

var daemonAddr = flag.String("daemon", "localhost:50051", "daemon gRPC address")

func main() {
	flag.Parse()

	if app.TryActivateExisting() {
		fmt.Println("[UI] Another instance is running, activating it")
		os.Exit(0)
	}

	// Force dark window decorations to match the app
	theme := os.Getenv("GTK_THEME")
	if theme == "" {
		theme = "Adwaita"
	}
	if i := strings.Index(theme, ":"); i >= 0 {
		theme = theme[:i]
	}
	os.Setenv("GTK_THEME", theme+":dark")

	startHidden := app.LoadStartMinimized()

	application := app.NewApp(*daemonAddr, startHidden)

	application.ListenSingleton()
	application.StartSystray(trayIcon)

	err := wails.Run(&options.App{
		Title:             "LibreSnitch",
		Width:             1024,
		Height:            768,
		MinWidth:          520,
		MinHeight:         300,
		StartHidden:   startHidden,
		OnBeforeClose: application.OnBeforeClose,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  application.Startup,
		OnShutdown: application.Shutdown,
		Bind: []interface{}{
			application,
		},
		Linux: &linux.Options{
			Icon:        appIcon,
			ProgramName: "LibreSnitch",
		},
	})
	if err != nil {
		panic(err)
	}
}
