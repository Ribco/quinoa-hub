package main

import (
	"embed"
	"io/fs"

	"github.com/Ribco/quinoa-hub/internal/installer"
	"github.com/Ribco/quinoa-hub/internal/registry"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

type App struct{}

func (a *App) Packages() ([]registry.Package, error) {
	return registry.Load("packages/manifests")
}

func (a *App) Installed() ([]installer.InstalledPackage, error) {
	return installer.List()
}

func (a *App) Version() string {
	return "0.8.0"
}

func main() {
	app := &App{}

	frontend, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		panic(err)
	}

	err = wails.Run(&options.App{
		Title:     "Quinoa Hub",
		Width:     1150,
		Height:    760,
		MinWidth:  800,
		MinHeight: 550,
		AssetServer: &assetserver.Options{
			Assets: frontend,
		},
		BackgroundColour: &options.RGBA{R: 16, G: 17, B: 23, A: 255},
		Bind:             []interface{}{app},
	})
	if err != nil {
		println("Quinoa Hub desktop error:", err.Error())
	}
}
