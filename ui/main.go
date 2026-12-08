package main

import (
	"embed"
	"flag"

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

var daemonAddr = flag.String("daemon", "localhost:50051", "daemon gRPC address")

func main() {
	flag.Parse()

	application := app.NewApp(*daemonAddr)

	application.StartSystray(appIcon)

	err := wails.Run(&options.App{
		Title:             "LibreSnitch",
		Width:             1024,
		Height:            768,
		MinWidth:          800,
		MinHeight:         600,
		HideWindowOnClose: true,
		Menu:              application.BuildMenu(),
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
