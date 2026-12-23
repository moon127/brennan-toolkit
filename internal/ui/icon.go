package ui

import (
	_ "embed"

	"fyne.io/fyne/v2"
)

//go:embed icon.png
var iconPNG []byte

// Icon is the app's icon, shown on its windows and in the taskbar. It's made
// from assets/icon.svg by scripts/icons.sh (D51).
var Icon = fyne.NewStaticResource("icon.png", iconPNG)
