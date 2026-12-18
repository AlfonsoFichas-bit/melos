//go:build linux

package ui

import (
	"context"
	"fmt"
	"os/exec"
	"reflect"
	"sync"
	"time"
)

var x11BlurMu sync.Mutex

// applyPlatformWindowBlur sets or clears the standard X11 compositor blur-behind property
// (_KDE_NET_WM_BLUR_BEHIND_REGION, honored by KDE KWin, Picom, Compton, and Compiz).
// Returns true if the GLFW window already has a per-pixel transparent framebuffer.
func applyPlatformWindowBlur(glfwWin reflect.Value, enabled bool, _ bool) bool {
	defer func() { _ = recover() }()

	perPixel := enabled && hasGLFWTransparentFramebuffer(glfwWin)

	xid := extractX11WindowID(glfwWin)
	if xid == 0 {
		return perPixel
	}

	xpropPath, err := exec.LookPath("xprop")
	if err != nil || xpropPath == "" {
		return perPixel
	}

	winHex := fmt.Sprintf("0x%x", xid)
	go func(path, id string, on bool) {
		x11BlurMu.Lock()
		defer x11BlurMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()

		var cmd *exec.Cmd
		if on {
			cmd = exec.CommandContext(
				ctx,
				path,
				"-id", id,
				"-f", "_KDE_NET_WM_BLUR_BEHIND_REGION", "32c",
				"-set", "_KDE_NET_WM_BLUR_BEHIND_REGION", "0",
			)
		} else {
			cmd = exec.CommandContext(
				ctx,
				path,
				"-id", id,
				"-remove", "_KDE_NET_WM_BLUR_BEHIND_REGION",
			)
		}
		_ = cmd.Run()
	}(xpropPath, winHex, enabled)

	return perPixel
}

func platformCanPositionWindow(glfwWin reflect.Value) bool {
	// X11 supports client-driven window positioning; Wayland does not.
	return extractX11WindowID(glfwWin) != 0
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

func extractX11WindowID(glfwWin reflect.Value) uint64 {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("GetX11Window")
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 1 {
		return 0
	}
	out := m.Call(nil)
	if len(out) != 1 || !out[0].IsValid() {
		return 0
	}
	switch out[0].Kind() {
	case reflect.Uint, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return out[0].Uint()
	case reflect.Int, reflect.Int32, reflect.Int64:
		v := out[0].Int()
		if v > 0 {
			return uint64(v)
		}
		return 0
	default:
		return 0
	}
}
