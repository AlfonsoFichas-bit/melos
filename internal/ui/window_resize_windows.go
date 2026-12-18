//go:build windows

package ui

import (
	"sync/atomic"
	"syscall"
	"unsafe"

	"fyne.io/fyne/v2"
)

const (
	win32WmNCHitTest = 0x0084
	win32GwlWndProc  = ^uintptr(3) // GWLP_WNDPROC (-4)

	win32HtClient      uintptr = 1
	win32HtLeft        uintptr = 10
	win32HtRight       uintptr = 11
	win32HtTop         uintptr = 12
	win32HtTopLeft     uintptr = 13
	win32HtTopRight    uintptr = 14
	win32HtBottom      uintptr = 15
	win32HtBottomLeft  uintptr = 16
	win32HtBottomRight uintptr = 17

	win32ResizeBorderLogical = 6.0
)

var (
	procSetWindowLongPtrW = user32DLL.NewProc("SetWindowLongPtrW")
	procSetWindowLongW    = user32DLL.NewProc("SetWindowLongW")
	procCallWindowProcW   = user32DLL.NewProc("CallWindowProcW")
	procIsZoomed          = user32DLL.NewProc("IsZoomed")
	procMonitorFromWindow = user32DLL.NewProc("MonitorFromWindow")
	procGetMonitorInfoW   = user32DLL.NewProc("GetMonitorInfoW")
	procGetDpiForWindow   = user32DLL.NewProc("GetDpiForWindow")
)

type win32MonitorInfo struct {
	Size    uint32
	Monitor win32Rect
	Work    win32Rect
	Flags   uint32
}

var (
	win32HookedHWND   atomic.Uintptr
	win32OrigWndProc  atomic.Uintptr
	win32DpiProcReady atomic.Bool
	win32DpiChecked   atomic.Bool
	win32SubclassAddr = syscall.NewCallback(win32SubclassWndProc)
)

// ensurePlatformWindowResize subclasses the borderless GLFW window procedure so the OS
// reports edge/corner hit-test codes, enabling native resizing without a title bar.
func ensurePlatformWindowResize(win fyne.Window) bool {
	if win == nil {
		return false
	}
	glfwWin, ok := extractGLFWWindow(win)
	if !ok {
		return false
	}
	hwnd := extractWin32HWND(glfwWin)
	if hwnd == 0 {
		return false
	}
	if win32HookedHWND.Load() == hwnd {
		return true
	}
	if procCallWindowProcW.Find() != nil {
		return false
	}

	proc := procSetWindowLongPtrW
	if unsafe.Sizeof(uintptr(0)) == 4 {
		proc = procSetWindowLongW
	}
	if proc.Find() != nil {
		return false
	}

	old, _, _ := proc.Call(hwnd, win32GwlWndProc, win32SubclassAddr)
	if old == 0 {
		return false
	}
	win32OrigWndProc.Store(old)
	win32HookedHWND.Store(hwnd)
	return true
}

func win32SubclassWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	orig := win32OrigWndProc.Load()
	if orig == 0 {
		return 0
	}
	ret, _, _ := procCallWindowProcW.Call(orig, hwnd, msg, wParam, lParam)
	if msg != win32WmNCHitTest || ret != win32HtClient {
		return ret
	}
	if hit := win32EdgeHitTest(hwnd, lParam); hit != 0 {
		return hit
	}
	return ret
}

func win32EdgeHitTest(hwnd, lParam uintptr) uintptr {
	if win32IsZoomedOrFullscreen(hwnd) {
		return 0
	}
	var rc win32Rect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return 0
	}
	x := int(int16(uint16(lParam)))
	y := int(int16(uint16(lParam >> 16)))
	return win32EdgeHitTestAt(x, y, rc, win32ResizeBorderPx(hwnd))
}

// win32EdgeHitTestAt returns the HT* resize code for a screen point inside rect, or 0.
func win32EdgeHitTestAt(x, y int, rect win32Rect, border int) uintptr {
	if border <= 0 {
		return 0
	}
	if x < int(rect.Left) || x >= int(rect.Right) || y < int(rect.Top) || y >= int(rect.Bottom) {
		return 0
	}
	left := x-int(rect.Left) < border
	right := int(rect.Right)-x <= border
	top := y-int(rect.Top) < border
	bottom := int(rect.Bottom)-y <= border
	switch {
	case top && left:
		return win32HtTopLeft
	case top && right:
		return win32HtTopRight
	case bottom && left:
		return win32HtBottomLeft
	case bottom && right:
		return win32HtBottomRight
	case left:
		return win32HtLeft
	case right:
		return win32HtRight
	case top:
		return win32HtTop
	case bottom:
		return win32HtBottom
	default:
		return 0
	}
}

func win32ResizeBorderPx(hwnd uintptr) int {
	if !win32DpiChecked.Swap(true) {
		win32DpiProcReady.Store(procGetDpiForWindow.Find() == nil)
	}
	scale := 1.0
	if win32DpiProcReady.Load() {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi >= 96 {
			scale = float64(dpi) / 96.0
		}
	}
	px := int(win32ResizeBorderLogical*scale + 0.5)
	if px < 4 {
		px = 4
	}
	return px
}

func win32IsZoomedOrFullscreen(hwnd uintptr) bool {
	if procIsZoomed.Find() == nil {
		if z, _, _ := procIsZoomed.Call(hwnd); z != 0 {
			return true
		}
	}
	if procMonitorFromWindow.Find() != nil || procGetMonitorInfoW.Find() != nil {
		return false
	}
	mon, _, _ := procMonitorFromWindow.Call(hwnd, 2) // MONITOR_DEFAULTTONEAREST
	if mon == 0 {
		return false
	}
	var rc win32Rect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return false
	}
	var mi win32MonitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return false
	}
	return rc == mi.Monitor
}
