//go:build windows

package ui

import (
	"reflect"
	"sync"
	"syscall"
	"unsafe"
)

var (
	user32DLL                    = syscall.NewLazyDLL("user32.dll")
	procSetWindowCompositionAttr = user32DLL.NewProc("SetWindowCompositionAttribute")
	procSetWindowPos             = user32DLL.NewProc("SetWindowPos")
	procGetCursorPos             = user32DLL.NewProc("GetCursorPos")
	procGetWindowRect            = user32DLL.NewProc("GetWindowRect")
	procLoadCursorW              = user32DLL.NewProc("LoadCursorW")
	procSetCursor                = user32DLL.NewProc("SetCursor")

	dwmapiDLL                     = syscall.NewLazyDLL("dwmapi.dll")
	procDwmIsCompositionEnabled   = dwmapiDLL.NewProc("DwmIsCompositionEnabled")
	procDwmEnableBlurBehindWindow = dwmapiDLL.NewProc("DwmEnableBlurBehindWindow")
	procDwmSetWindowAttribute     = dwmapiDLL.NewProc("DwmSetWindowAttribute")

	gdi32DLL          = syscall.NewLazyDLL("gdi32.dll")
	procCreateRectRgn = gdi32DLL.NewProc("CreateRectRgn")
	procDeleteObject  = gdi32DLL.NewProc("DeleteObject")

	ntdllDLL          = syscall.NewLazyDLL("ntdll.dll")
	procRtlGetVersion = ntdllDLL.NewProc("RtlGetVersion")

	winBuildOnce   sync.Once
	cachedWinBuild uint32
)

const (
	wcaAccentPolicy               uint32 = 19
	accentDisabled                uint32 = 0
	accentEnableBlurBehind        uint32 = 3
	accentEnableAcrylicBlurBehind uint32 = 4

	dwmBbEnable     uint32 = 0x00000001
	dwmBbBlurRegion uint32 = 0x00000002

	dwmwaUseImmersiveDarkMode uint32 = 20

	swpNoSize        uintptr = 0x0001
	swpNoMove        uintptr = 0x0002
	swpNoZOrder      uintptr = 0x0004
	swpNoActivate    uintptr = 0x0010
	swpFrameChanged  uintptr = 0x0020
	swpRefreshFlags  uintptr = swpNoMove | swpNoSize | swpNoZOrder | swpNoActivate | swpFrameChanged
	swpDragMoveFlags uintptr = swpNoSize | swpNoZOrder | swpNoActivate
)

type win32AccentPolicy struct {
	AccentState   uint32
	AccentFlags   uint32
	GradientColor uint32
	AnimationID   uint32
}

type win32CompositionAttribData struct {
	Attrib uint32
	PvData unsafe.Pointer
	CbData uintptr
}

type win32DwmBlurBehind struct {
	DwFlags                uint32
	FEnable                int32
	HRgnBlur               uintptr
	FTransitionOnMaximized int32
}

type win32OSVersionInfoW struct {
	OSVersionInfoSize uint32
	MajorVersion      uint32
	MinorVersion      uint32
	BuildNumber       uint32
	PlatformID        uint32
	CSDVersion        [128]uint16
}

type win32Point struct {
	X int32
	Y int32
}

type win32Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

var win32DragState struct {
	active        bool
	hwnd          uintptr
	startCursor   win32Point
	startWinPos   win32Point
	downgradedW10 bool
	blurWasDark   bool
}

func windowsBuildNumber() uint32 {
	winBuildOnce.Do(func() {
		if err := procRtlGetVersion.Find(); err != nil {
			cachedWinBuild = 19045
			return
		}
		var info win32OSVersionInfoW
		info.OSVersionInfoSize = uint32(unsafe.Sizeof(info))
		status, _, _ := procRtlGetVersion.Call(uintptr(unsafe.Pointer(&info)))
		if status == 0 && info.BuildNumber > 0 {
			cachedWinBuild = info.BuildNumber
		} else {
			cachedWinBuild = 19045
		}
	})
	return cachedWinBuild
}

func abgrColor(a, r, g, b uint8) uint32 {
	return uint32(a)<<24 | uint32(b)<<16 | uint32(g)<<8 | uint32(r)
}

// applyPlatformWindowBlur configures per-pixel OpenGL framebuffer alpha and DWM Acrylic blur
// on borderless (WS_POPUP) Windows 10 & Windows 11 windows.
// Returns true when per-pixel framebuffer alpha compositing is active.
func applyPlatformWindowBlur(glfwWin reflect.Value, enabled bool, isDark bool) bool {
	defer func() { _ = recover() }()

	hwnd := extractWin32HWND(glfwWin)
	if hwnd == 0 {
		return false
	}

	// Sync Windows 10/11 immersive dark mode hint
	if err := procDwmSetWindowAttribute.Find(); err == nil {
		var darkFlag int32
		if isDark {
			darkFlag = 1
		}
		_, _, _ = procDwmSetWindowAttribute.Call(
			hwnd,
			uintptr(dwmwaUseImmersiveDarkMode),
			uintptr(unsafe.Pointer(&darkFlag)),
			unsafe.Sizeof(darkFlag),
		)
	}

	if !enabled {
		_ = setWin32AccentPolicy(hwnd, accentDisabled, isDark)
		_ = setWin32PerPixelAlpha(hwnd, false)
		refreshWin32CompositionFrame(hwnd)
		return false
	}

	if !isDwmCompositionEnabled() {
		return false
	}

	// Ensure WS_EX_LAYERED whole-window alpha is cleared BEFORE activating DWM per-pixel Acrylic
	setGLFWWindowOpacity(glfwWin, 1.0)

	if !setWin32PerPixelAlpha(hwnd, true) {
		return false
	}

	// Prefer deep 30px Acrylic Gaussian blur (Windows 10 1803+ & Windows 11),
	// falling back to standard DWM blur-behind on older builds.
	desiredState := accentEnableAcrylicBlurBehind
	if windowsBuildNumber() < 17134 {
		desiredState = accentEnableBlurBehind
	}
	ok := setWin32AccentPolicy(hwnd, desiredState, isDark)
	if !ok && desiredState == accentEnableAcrylicBlurBehind {
		ok = setWin32AccentPolicy(hwnd, accentEnableBlurBehind, isDark)
	}
	if !ok {
		_ = setWin32PerPixelAlpha(hwnd, false)
		return false
	}

	refreshWin32CompositionFrame(hwnd)
	return true
}

func isDwmCompositionEnabled() bool {
	if err := procDwmIsCompositionEnabled.Find(); err != nil {
		return false
	}
	var enabled int32
	hr, _, _ := procDwmIsCompositionEnabled.Call(uintptr(unsafe.Pointer(&enabled)))
	return int32(uint32(hr)) >= 0 && enabled != 0
}

// setWin32PerPixelAlpha activates or deactivates WGL per-pixel OpenGL alpha compositing in DWM
// using an empty (0, 0, -1, -1) blur region (same mechanism used by GLFW/Winit transparent framebuffers).
func setWin32PerPixelAlpha(hwnd uintptr, enable bool) bool {
	if err := procDwmEnableBlurBehindWindow.Find(); err != nil {
		return false
	}

	if !enable {
		bb := win32DwmBlurBehind{
			DwFlags: dwmBbEnable,
			FEnable: 0,
		}
		hr, _, _ := procDwmEnableBlurBehindWindow.Call(hwnd, uintptr(unsafe.Pointer(&bb)))
		return int32(uint32(hr)) >= 0
	}

	var rgn uintptr
	if err := procCreateRectRgn.Find(); err == nil {
		negOne := ^uintptr(0)
		rgn, _, _ = procCreateRectRgn.Call(0, 0, negOne, negOne)
	}
	defer func() {
		if rgn != 0 && procDeleteObject.Find() == nil {
			_, _, _ = procDeleteObject.Call(rgn)
		}
	}()

	flags := dwmBbEnable
	if rgn != 0 {
		flags |= dwmBbBlurRegion
	}
	bb := win32DwmBlurBehind{
		DwFlags:  flags,
		FEnable:  1,
		HRgnBlur: rgn,
	}
	hr, _, _ := procDwmEnableBlurBehindWindow.Call(hwnd, uintptr(unsafe.Pointer(&bb)))
	return int32(uint32(hr)) >= 0
}

func setWin32AccentPolicy(hwnd uintptr, accentState uint32, isDark bool) bool {
	if err := procSetWindowCompositionAttr.Find(); err != nil {
		return false
	}

	var policy win32AccentPolicy
	policy.AccentState = accentState
	if accentState != accentDisabled {
		policy.AccentFlags = 2
		// Non-zero alpha in GradientColor is mandatory on Windows 11 22H2+ for Acrylic blur to render,
		// while keeping alpha subtle so Fyne's OpenGL surface alpha controls 0%-50% transparency linearly.
		if isDark {
			policy.GradientColor = abgrColor(0x12, 0x18, 0x18, 0x1B)
		} else {
			policy.GradientColor = abgrColor(0x0E, 0xF7, 0xF7, 0xF8)
		}
	}

	data := win32CompositionAttribData{
		Attrib: wcaAccentPolicy,
		PvData: unsafe.Pointer(&policy),
		CbData: unsafe.Sizeof(policy),
	}
	ret, _, _ := procSetWindowCompositionAttr.Call(
		hwnd,
		uintptr(unsafe.Pointer(&data)),
	)
	return ret != 0
}

func refreshWin32CompositionFrame(hwnd uintptr) {
	if err := procSetWindowPos.Find(); err == nil {
		_, _, _ = procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpRefreshFlags)
	}
}

func platformCanPositionWindow(_ reflect.Value) bool {
	return true
}

func platformBeginWindowDrag(glfwWin reflect.Value, blurEnabled bool, isDark bool) bool {
	hwnd := extractWin32HWND(glfwWin)
	if hwnd == 0 || procGetCursorPos.Find() != nil || procGetWindowRect.Find() != nil || procSetWindowPos.Find() != nil {
		return false
	}

	var cur win32Point
	if ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur))); ret == 0 {
		return false
	}
	var rect win32Rect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ret == 0 {
		return false
	}

	win32DragState.active = true
	win32DragState.hwnd = hwnd
	win32DragState.startCursor = cur
	win32DragState.startWinPos = win32Point{X: rect.Left, Y: rect.Top}
	win32DragState.downgradedW10 = false
	win32DragState.blurWasDark = isDark

	// On Windows 10 (build < 22000), temporarily switch from Acrylic (4) to fast BlurBehind (3)
	// while dragging so window movement stays 60+ FPS, then restore Acrylic (4) on DragEnd.
	if blurEnabled && windowsBuildNumber() >= 17134 && windowsBuildNumber() < 22000 {
		if setWin32AccentPolicy(hwnd, accentEnableBlurBehind, isDark) {
			win32DragState.downgradedW10 = true
		}
	}
	return true
}

func platformUpdateWindowDrag() bool {
	if !win32DragState.active || win32DragState.hwnd == 0 {
		return false
	}
	var cur win32Point
	if ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur))); ret == 0 {
		return false
	}
	newX := int(win32DragState.startWinPos.X + (cur.X - win32DragState.startCursor.X))
	newY := int(win32DragState.startWinPos.Y + (cur.Y - win32DragState.startCursor.Y))
	_, _, _ = procSetWindowPos.Call(
		win32DragState.hwnd,
		0,
		uintptr(newX),
		uintptr(newY),
		0,
		0,
		swpDragMoveFlags,
	)
	return true
}

func platformEndWindowDrag(blurEnabled bool, isDark bool) {
	if !win32DragState.active {
		return
	}
	hwnd := win32DragState.hwnd
	downgraded := win32DragState.downgradedW10
	win32DragState.active = false
	win32DragState.hwnd = 0
	win32DragState.downgradedW10 = false

	if downgraded && hwnd != 0 && blurEnabled {
		_ = setWin32AccentPolicy(hwnd, accentEnableAcrylicBlurBehind, isDark)
	}
}

const (
	idcSizeNWSE uintptr = 32642
	idcSizeNESW uintptr = 32643
	idcSizeWE   uintptr = 32644
	idcSizeNS   uintptr = 32645
)

var win32ResizeState struct {
	active        bool
	hwnd          uintptr
	dir           resizeDir
	startCursor   win32Point
	startRect     win32Rect
	minW          int32
	minH          int32
	cursorHandle  uintptr
	downgradedW10 bool
}

var (
	win32CursorsOnce sync.Once
	curSizeNWSE      uintptr
	curSizeNESW      uintptr
	curSizeWE        uintptr
	curSizeNS        uintptr
)

func initWin32ResizeCursors() {
	win32CursorsOnce.Do(func() {
		if procLoadCursorW.Find() != nil {
			return
		}
		curSizeNWSE, _, _ = procLoadCursorW.Call(0, idcSizeNWSE)
		curSizeNESW, _, _ = procLoadCursorW.Call(0, idcSizeNESW)
		curSizeWE, _, _ = procLoadCursorW.Call(0, idcSizeWE)
		curSizeNS, _, _ = procLoadCursorW.Call(0, idcSizeNS)
	})
}

func win32CursorForResizeDir(dir resizeDir) uintptr {
	initWin32ResizeCursors()
	switch dir {
	case resizeTopLeft, resizeBottomRight:
		return curSizeNWSE
	case resizeTopRight, resizeBottomLeft:
		return curSizeNESW
	case resizeLeft, resizeRight:
		return curSizeWE
	case resizeTop, resizeBottom:
		return curSizeNS
	default:
		return 0
	}
}

func platformApplyResizeHoverCursor(dir resizeDir) {
	if cur := win32CursorForResizeDir(dir); cur != 0 && procSetCursor.Find() == nil {
		_, _, _ = procSetCursor.Call(cur)
	}
}

func platformBeginWindowResize(glfwWin reflect.Value, dir resizeDir, minW, minH int, blurEnabled bool, isDark bool) bool {
	hwnd := extractWin32HWND(glfwWin)
	if hwnd == 0 || dir == resizeNone {
		return false
	}
	if procGetCursorPos.Find() != nil || procGetWindowRect.Find() != nil || procSetWindowPos.Find() != nil {
		return false
	}

	var cur win32Point
	if ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur))); ret == 0 {
		return false
	}
	var rect win32Rect
	if ret, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); ret == 0 {
		return false
	}

	if minW < 200 {
		minW = 200
	}
	if minH < 200 {
		minH = 200
	}

	win32ResizeState.active = true
	win32ResizeState.hwnd = hwnd
	win32ResizeState.dir = dir
	win32ResizeState.startCursor = cur
	win32ResizeState.startRect = rect
	win32ResizeState.minW = int32(minW)
	win32ResizeState.minH = int32(minH)
	win32ResizeState.cursorHandle = win32CursorForResizeDir(dir)
	win32ResizeState.downgradedW10 = false

	if win32ResizeState.cursorHandle != 0 && procSetCursor.Find() == nil {
		_, _, _ = procSetCursor.Call(win32ResizeState.cursorHandle)
	}

	if blurEnabled && windowsBuildNumber() >= 17134 && windowsBuildNumber() < 22000 {
		if setWin32AccentPolicy(hwnd, accentEnableBlurBehind, isDark) {
			win32ResizeState.downgradedW10 = true
		}
	}
	return true
}

func platformUpdateWindowResize() bool {
	if !win32ResizeState.active || win32ResizeState.hwnd == 0 {
		return false
	}
	var cur win32Point
	if ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&cur))); ret == 0 {
		return false
	}

	dx := cur.X - win32ResizeState.startCursor.X
	dy := cur.Y - win32ResizeState.startCursor.Y

	left := win32ResizeState.startRect.Left
	top := win32ResizeState.startRect.Top
	right := win32ResizeState.startRect.Right
	bottom := win32ResizeState.startRect.Bottom
	dir := win32ResizeState.dir

	if dir&resizeRight != 0 {
		right += dx
		if right-left < win32ResizeState.minW {
			right = left + win32ResizeState.minW
		}
	}
	if dir&resizeLeft != 0 {
		left += dx
		if right-left < win32ResizeState.minW {
			left = right - win32ResizeState.minW
		}
	}
	if dir&resizeBottom != 0 {
		bottom += dy
		if bottom-top < win32ResizeState.minH {
			bottom = top + win32ResizeState.minH
		}
	}
	if dir&resizeTop != 0 {
		top += dy
		if bottom-top < win32ResizeState.minH {
			top = bottom - win32ResizeState.minH
		}
	}

	w := int(right - left)
	h := int(bottom - top)
	_, _, _ = procSetWindowPos.Call(
		win32ResizeState.hwnd,
		0,
		uintptr(int(left)),
		uintptr(int(top)),
		uintptr(w),
		uintptr(h),
		swpNoZOrder|swpNoActivate,
	)

	if win32ResizeState.cursorHandle != 0 && procSetCursor.Find() == nil {
		_, _, _ = procSetCursor.Call(win32ResizeState.cursorHandle)
	}
	return true
}

func platformEndWindowResize(blurEnabled bool, isDark bool) {
	if !win32ResizeState.active {
		return
	}
	hwnd := win32ResizeState.hwnd
	downgraded := win32ResizeState.downgradedW10
	win32ResizeState.active = false
	win32ResizeState.hwnd = 0
	win32ResizeState.cursorHandle = 0
	win32ResizeState.downgradedW10 = false

	if downgraded && hwnd != 0 && blurEnabled {
		_ = setWin32AccentPolicy(hwnd, accentEnableAcrylicBlurBehind, isDark)
	}
}

func extractWin32HWND(glfwWin reflect.Value) uintptr {
	m := glfwWin.MethodByName("GetWin32Window")
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 1 {
		return 0
	}
	out := m.Call(nil)
	if len(out) != 1 || !out[0].IsValid() {
		return 0
	}
	switch out[0].Kind() {
	case reflect.Uintptr, reflect.Uint, reflect.Uint64, reflect.Uint32:
		return uintptr(out[0].Uint())
	case reflect.UnsafePointer, reflect.Ptr:
		return out[0].Pointer()
	default:
		return 0
	}
}
