// GoSpec GUI entry point (Wails v3). The window is a WebView2 page served
// from the embedded frontend/dist folder; the Go App service in app.go is
// the only bridge to the collectors. Build for Windows with:
//
//	GOOS=windows CGO_ENABLED=0 go build -tags production -ldflags "-w -s -H windowsgui"
//
// -tags production is required by the Wails v3 runtime guard, and
// -H windowsgui keeps a console window from opening beside the app
// (verify afterwards: `go version -m` lists -tags=production and the PE
// subsystem is 2).
package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"gospec/collect"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	dist, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		log.Fatal(err)
	}
	wapp := application.New(application.Options{
		Name:        "GoSpec",
		Description: "GoSpec - system information, specifications and quick benchmarks for this PC.",
		Services: []application.Service{
			application.NewService(NewApp()),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(dist),
		},
	})
	wapp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:          "GoSpec v" + collect.AppVersion,
		Width:          1180,
		Height:         800,
		MinWidth:       940,
		MinHeight:      620,
		URL:            "/",
		BackgroundType: application.BackgroundTypeTranslucent,
		Windows: application.WindowsWindow{
			BackdropType: application.Mica,
		},
		Mac: application.MacWindow{
			Backdrop: application.MacBackdropTranslucent,
		},
	})
	if err := wapp.Run(); err != nil {
		log.Fatal(err)
	}
}
