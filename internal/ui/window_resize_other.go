//go:build !windows

package ui

import "fyne.io/fyne/v2"

// ensurePlatformWindowResize is currently a no-op on non-Windows platforms.
func ensurePlatformWindowResize(_ fyne.Window) bool {
	return false
}
