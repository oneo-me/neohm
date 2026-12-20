package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	nsgo.Run(runApp, nsgo.HideDock(), nsgo.Appearance(core.AppearanceDark))
}

func runApp(app *core.Scope) {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	dir := filepath.Join(home, ".neohm")
	a := newApplication(filepath.Join(dir, "config.yaml"))
	a.config, err = loadConfig(a.path)
	if err != nil {
		a.report("loadError", err)
	}
	a.address, a.token = a.config.Address, a.config.Token
	if a.config.Language != "" {
		app.SetLocale(a.config.Language)
	}
	a.start(app)
}
