// Command desktop es la app de escritorio (Wails v3). No contiene el motor:
// lo lanza como proceso aparte (agentd) y le habla por el socket del usuario.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppVersion es la versión de la app; se puede fijar con -ldflags -X.
var AppVersion = "0.1.0-dev"

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        "Agent Helper",
		Description: "Agentes de IA locales",
		Services: []application.Service{
			application.NewService(&EngineService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Agent Helper",
		Width:     1100,
		Height:    740,
		MinWidth:  760,
		MinHeight: 480,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(17, 18, 23),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
