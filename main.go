// SPDX-License-Identifier: MIT
// Copyright (c) 2026 regnoz202

// Command tradio is the desktop entry point: it creates the Wails app,
// the main window, and registers the services exposed to the frontend.
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        "Tradio",
		Description: "Lightweight multi-connection download manager",
		// Services from internal/app are registered here once they exist.
		Services: []application.Service{},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Tradio",
		Width:            1000,
		Height:           618,
		BackgroundColour: application.NewRGB(24, 24, 27),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
