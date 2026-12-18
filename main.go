package main

import (
	"os"

	"fyne.io/fyne/v2/app"

	"melos/internal/ui"
)

func main() {
	a := app.NewWithID("com.melos.player")
	playerApp := ui.NewApp(a, os.Args[1:])
	playerApp.ShowAndRun()
}
