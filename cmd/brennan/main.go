// Command brennan is Brennan Toolkit: with no arguments it opens the app, otherwise it runs a CLI command.
// Keep this file to wiring only: it is the one file excluded from the coverage gate (D7).
package main

import (
	"os"

	"fyne.io/fyne/v2/app"

	"github.com/moon127/brennan-toolkit/internal/cli"
	"github.com/moon127/brennan-toolkit/internal/ui"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, func() error {
		ui.NewHome(app.NewWithID(ui.AppID), ui.DefaultEnv()).Window.ShowAndRun()
		return nil
	}))
}
