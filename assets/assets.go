// Package assets embeds the SVG icon sources used by the Melos UI.
package assets

import "embed"

// Icons contains the original white SVG icon files from this directory.
//
//go:embed *.svg
var Icons embed.FS

// AppIcon contains the PNG application logo used as the app and window icon.
//
//go:embed logo/melos_icon.png
var AppIcon []byte
