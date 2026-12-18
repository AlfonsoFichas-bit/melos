//go:build !windows && !linux

package ui

import "reflect"

func applyPlatformWindowBlur(glfwWin reflect.Value, enabled bool, _ bool) bool {
	// On macOS and other desktop targets, check if per-pixel framebuffer alpha is active;
	// otherwise window_bridge applies native Cocoa/GLFW window translucency via SetOpacity.
	return enabled && hasGLFWTransparentFramebuffer(glfwWin)
}

func platformCanPositionWindow(_ reflect.Value) bool {
	return true
}

func platformBeginWindowDrag(_ reflect.Value, _ bool, _ bool) bool {
	return false
}

func platformUpdateWindowDrag() bool {
	return false
}

func platformEndWindowDrag(_ bool, _ bool) {}

func platformBeginWindowResize(_ reflect.Value, _ resizeDir, _, _ int, _ bool, _ bool) bool {
	return false
}

func platformUpdateWindowResize() bool {
	return false
}

func platformEndWindowResize(_ bool, _ bool) {}

func platformApplyResizeHoverCursor(_ resizeDir) {}
