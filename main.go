package main

import (
	"context"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/va3mw/FlexRadio-Broadcast-Wedge/frontend"
	"github.com/va3mw/FlexRadio-Broadcast-Wedge/internal/config"
	"github.com/va3mw/FlexRadio-Broadcast-Wedge/internal/logx"
	"github.com/va3mw/FlexRadio-Broadcast-Wedge/internal/service"
	"github.com/va3mw/FlexRadio-Broadcast-Wedge/internal/wailssetup"
	"github.com/va3mw/FlexRadio-Broadcast-Wedge/internal/winsetup"
)

const version = service.Version

func main() {
	winsetup.Startup() // must be first: this may be the elevated installer
	cfg := config.Load()
	l := logx.New(filepath.Join(config.Dir(), "logs"))
	l.Log(logx.Info, "app", "Broadcast Wedge %s starting; settings in %s", version, config.Dir())

	app := NewApp(l, cfg)
	setup := &wailssetup.Setup{
		Program: winsetup.Program{Name: "BroadcastWedge", Desc: "Shows FlexRadios across a VPN"},
		Warning: "Relayed radios drop out for a few seconds.",
		Log:     func(msg string) { l.Log(logx.Info, "app", "%s", msg) },
	}
	err := wails.Run(&options.App{
		Title:     "Broadcast Wedge " + version,
		Width:     380,
		Height:    640,
		MinWidth:  340,
		MinHeight: 420,
		AssetServer: &assetserver.Options{
			Assets: frontend.Assets,
		},
		BackgroundColour: &options.RGBA{R: 236, G: 236, B: 236, A: 1},
		OnStartup: func(ctx context.Context) {
			setup.Ctx = ctx
			app.startup(ctx)
		},
		OnShutdown: app.shutdown,
		Bind:       []interface{}{app, setup},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "va3mw-broadcastwedge-2",
		},
		Windows: &windows.Options{},
	})
	if err != nil {
		l.Log(logx.Error, "app", "wails: %v", err)
	}
}
