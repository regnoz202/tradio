package main

import (
	"embed"
	"log"
	"os"

	"github.com/regnoz202/tradio/internal/app/shell"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var appIcon []byte

//go:embed build/tray/tray.png
var trayIcon []byte

//go:embed build/tray/tray-template.png
var trayTemplate []byte

var version = "0.1.0"

func main() {
	err := shell.Run(shell.RunOptions{
		Assets:       assets,
		Args:         os.Args[1:],
		Version:      version,
		AppIcon:      appIcon,
		TrayIcon:     trayIcon,
		TrayTemplate: trayTemplate,
	})
	if err != nil {
		log.Fatal(err)
	}
}
