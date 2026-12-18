package ui

import (
	"math"
	"reflect"
	"strings"
	"unsafe"

	"fyne.io/fyne/v2"
)

const (
	glfwResizableAttrib              = 0x00020003
	glfwTransparentFramebufferAttrib = 0x0002000A
)

// resizeDir encodes which edge(s) of the borderless window are being dragged.
type resizeDir uint8

const (
	resizeNone   resizeDir = 0
	resizeLeft   resizeDir = 1 << 0
	resizeRight  resizeDir = 1 << 1
	resizeTop    resizeDir = 1 << 2
	resizeBottom resizeDir = 1 << 3

	resizeTopLeft     = resizeTop | resizeLeft
	resizeTopRight    = resizeTop | resizeRight
	resizeBottomLeft  = resizeBottom | resizeLeft
	resizeBottomRight = resizeBottom | resizeRight
)

// windowEffectsManager coordinates OS desktop blur-behind, per-pixel OpenGL surface alpha,
// and fallback whole-window GLFW opacity without redundant native syscalls.
type windowEffectsManager struct {
	initialized   bool
	perPixelAlpha bool
	surfaceAlpha  uint8
	lastBlur      bool
	lastDark      bool
	lastOpacity   float64
}

func (m *windowEffectsManager) Invalidate() {
	m.initialized = false
}

func (m *windowEffectsManager) SurfaceState() (perPixel bool, alpha uint8) {
	if !m.initialized || !m.perPixelAlpha {
		return false, 255
	}
	return true, m.surfaceAlpha
}

// Apply updates the underlying OS/GLFW window blur-behind, resizability, and translucency state.
// Must be invoked on the Fyne main UI thread.
// Returns (ready, perPixelTranslucent, surfaceAlpha).
func (m *windowEffectsManager) Apply(win fyne.Window, blurEnabled bool, transparencyPct float64, isDark bool, force bool) (bool, bool, uint8) {
	glfwWin, ok := extractGLFWWindow(win)
	if !ok {
		return false, false, 255
	}

	if force || !m.initialized {
		ensureGLFWWindowResizable(glfwWin)
	}

	if transparencyPct < 0 {
		transparencyPct = 0
	} else if transparencyPct > 50 {
		transparencyPct = 50
	}

	effectiveFrac := 0.0
	if blurEnabled {
		effectiveFrac = transparencyPct / 100.0
	}

	needBlurSync := force || !m.initialized || m.lastBlur != blurEnabled || (blurEnabled && m.lastDark != isDark)
	if needBlurSync {
		m.perPixelAlpha = applyPlatformWindowBlur(glfwWin, blurEnabled, isDark)
		m.lastBlur = blurEnabled
		m.lastDark = isDark
		if blurEnabled && m.perPixelAlpha {
			m.lastOpacity = 1.0
		}
	}

	var targetGLFWOpacity float64
	if blurEnabled && m.perPixelAlpha {
		// Per-pixel mode (Windows 10/11 DWM Acrylic + WGL alpha):
		// Keep GLFW window opacity at 1.0 so text, icons, seekbar, and album covers remain 100% crisp,
		// while Fyne's background surfaces control translucency over the blurred backdrop.
		targetGLFWOpacity = 1.0
		alphaF := math.Round((1.0 - effectiveFrac) * 255.0)
		if alphaF < 127 {
			alphaF = 127
		} else if alphaF > 255 {
			alphaF = 255
		}
		m.surfaceAlpha = uint8(alphaF)
	} else {
		// Fallback whole-window mode (24-bit X11 + KWin/Picom blur, macOS NSWindow alpha):
		// Keep Fyne surfaces at alpha 255 (never dim RGB) and apply translucency via GLFW SetOpacity.
		m.surfaceAlpha = 255
		targetGLFWOpacity = 1.0 - effectiveFrac
		if targetGLFWOpacity < 0.50 {
			targetGLFWOpacity = 0.50
		} else if targetGLFWOpacity > 1.0 {
			targetGLFWOpacity = 1.0
		}
	}

	needOpacitySync := force || !m.initialized || math.Abs(m.lastOpacity-targetGLFWOpacity) > 0.002
	if needOpacitySync {
		setGLFWWindowOpacity(glfwWin, targetGLFWOpacity)
		m.lastOpacity = targetGLFWOpacity
	}

	m.initialized = true
	return true, m.perPixelAlpha && blurEnabled, m.surfaceAlpha
}

// windowDragController enables smooth mouse dragging of the borderless player window.
type windowDragController struct {
	dragging    bool
	nativeWin32 bool
	canMoveGLFW bool
	anchorAbs   fyne.Position
}

func (d *windowDragController) Dragged(win fyne.Window, ev *fyne.DragEvent, blurEnabled bool, isDark bool) {
	if win == nil || ev == nil || win.FullScreen() {
		return
	}

	if !d.dragging {
		glfwWin, ok := extractGLFWWindow(win)
		if !ok {
			return
		}
		d.dragging = true
		d.anchorAbs = fyne.NewPos(ev.AbsolutePosition.X-ev.Dragged.DX, ev.AbsolutePosition.Y-ev.Dragged.DY)
		if platformBeginWindowDrag(glfwWin, blurEnabled, isDark) {
			d.nativeWin32 = true
			d.canMoveGLFW = false
		} else {
			d.nativeWin32 = false
			d.canMoveGLFW = platformCanPositionWindow(glfwWin)
		}
	}

	if d.nativeWin32 {
		_ = platformUpdateWindowDrag()
		return
	}
	if !d.canMoveGLFW {
		return
	}

	glfwWin, ok := extractGLFWWindow(win)
	if !ok {
		return
	}
	winX, winY, okPos := getGLFWWindowPos(glfwWin)
	if !okPos {
		return
	}

	scaleX, scaleY := glfwScreenCoordScale(win, glfwWin)
	dx := int(math.Round(float64(ev.AbsolutePosition.X-d.anchorAbs.X) * scaleX))
	dy := int(math.Round(float64(ev.AbsolutePosition.Y-d.anchorAbs.Y) * scaleY))
	if dx == 0 && dy == 0 {
		return
	}
	setGLFWWindowPos(glfwWin, winX+dx, winY+dy)
}

func (d *windowDragController) DragEnd(blurEnabled bool, isDark bool) {
	if !d.dragging {
		return
	}
	if d.nativeWin32 {
		platformEndWindowDrag(blurEnabled, isDark)
	}
	d.dragging = false
	d.nativeWin32 = false
	d.canMoveGLFW = false
}

// windowResizeController enables smooth 8-direction edge & corner resizing on borderless windows
// without adding an OS titlebar.
type windowResizeController struct {
	resizing    bool
	dir         resizeDir
	nativeWin32 bool
	canMoveGLFW bool

	// Initial GLFW screen-space rectangle & grab margins (macOS / Linux X11)
	startLeft   int
	startTop    int
	startRight  int
	startBottom int
	grabLeft    float64
	grabTop     float64
	grabRight   float64
	grabBottom  float64
	minScreenW  int
	minScreenH  int

	// Fallback DP grab margins (Linux Wayland right/bottom resize)
	grabRightDP  float32
	grabBottomDP float32
}

func (r *windowResizeController) Dragged(win fyne.Window, dir resizeDir, ev *fyne.DragEvent, minDP fyne.Size, blurEnabled bool, isDark bool) {
	if win == nil || ev == nil || dir == resizeNone || win.FullScreen() {
		return
	}

	if !r.resizing {
		glfwWin, ok := extractGLFWWindow(win)
		if !ok {
			return
		}
		scaleX, scaleY := glfwScreenCoordScale(win, glfwWin)
		minW := int(math.Ceil(float64(minDP.Width) * scaleX))
		minH := int(math.Ceil(float64(minDP.Height) * scaleY))
		if minW < 240 {
			minW = 240
		}
		if minH < 240 {
			minH = 240
		}

		r.resizing = true
		r.dir = dir
		r.minScreenW = minW
		r.minScreenH = minH

		if platformBeginWindowResize(glfwWin, dir, minW, minH, blurEnabled, isDark) {
			r.nativeWin32 = true
			r.canMoveGLFW = false
		} else {
			r.nativeWin32 = false
			r.canMoveGLFW = platformCanPositionWindow(glfwWin)

			startAbsX := ev.AbsolutePosition.X - ev.Dragged.DX
			startAbsY := ev.AbsolutePosition.Y - ev.Dragged.DY
			canvasSz := win.Canvas().Size()
			r.grabRightDP = canvasSz.Width - startAbsX
			r.grabBottomDP = canvasSz.Height - startAbsY

			if r.canMoveGLFW {
				wx, wy, okP := getGLFWWindowPos(glfwWin)
				ww, wh, okS := getGLFWWindowSize(glfwWin)
				if okP && okS {
					r.startLeft = wx
					r.startTop = wy
					r.startRight = wx + ww
					r.startBottom = wy + wh
					r.grabLeft = float64(startAbsX) * scaleX
					r.grabTop = float64(startAbsY) * scaleY
					r.grabRight = float64(ww) - float64(startAbsX)*scaleX
					r.grabBottom = float64(wh) - float64(startAbsY)*scaleY
				} else {
					r.canMoveGLFW = false
				}
			}
		}
	}

	if r.nativeWin32 {
		_ = platformUpdateWindowResize()
		return
	}

	glfwWin, ok := extractGLFWWindow(win)
	if !ok {
		return
	}

	if r.canMoveGLFW {
		curX, curY, okP := getGLFWWindowPos(glfwWin)
		curW, curH, okS := getGLFWWindowSize(glfwWin)
		if !okP || !okS {
			return
		}
		scaleX, scaleY := glfwScreenCoordScale(win, glfwWin)
		cursorScreenX := float64(curX) + float64(ev.AbsolutePosition.X)*scaleX
		cursorScreenY := float64(curY) + float64(ev.AbsolutePosition.Y)*scaleY

		left := r.startLeft
		top := r.startTop
		right := r.startRight
		bottom := r.startBottom

		if r.dir&resizeRight != 0 {
			right = int(math.Round(cursorScreenX + r.grabRight))
			if right-left < r.minScreenW {
				right = left + r.minScreenW
			}
		}
		if r.dir&resizeLeft != 0 {
			left = int(math.Round(cursorScreenX - r.grabLeft))
			if right-left < r.minScreenW {
				left = right - r.minScreenW
			}
		}
		if r.dir&resizeBottom != 0 {
			bottom = int(math.Round(cursorScreenY + r.grabBottom))
			if bottom-top < r.minScreenH {
				bottom = top + r.minScreenH
			}
		}
		if r.dir&resizeTop != 0 {
			top = int(math.Round(cursorScreenY - r.grabTop))
			if bottom-top < r.minScreenH {
				top = bottom - r.minScreenH
			}
		}

		newW := right - left
		newH := bottom - top
		if newW != curW || newH != curH {
			setGLFWWindowSize(glfwWin, newW, newH)
		}
		if left != curX || top != curY {
			setGLFWWindowPos(glfwWin, left, top)
		}
		return
	}

	// Wayland fallback (client window move disallowed, right/bottom size changes supported)
	curSz := win.Canvas().Size()
	targetW := curSz.Width
	targetH := curSz.Height
	if r.dir&resizeRight != 0 {
		targetW = ev.AbsolutePosition.X + r.grabRightDP
		if targetW < minDP.Width {
			targetW = minDP.Width
		}
	}
	if r.dir&resizeBottom != 0 {
		targetH = ev.AbsolutePosition.Y + r.grabBottomDP
		if targetH < minDP.Height {
			targetH = minDP.Height
		}
	}
	if math.Abs(float64(targetW-curSz.Width)) >= 1 || math.Abs(float64(targetH-curSz.Height)) >= 1 {
		win.Resize(fyne.NewSize(targetW, targetH))
	}
}

func (r *windowResizeController) DragEnd(blurEnabled bool, isDark bool) {
	if !r.resizing {
		return
	}
	if r.nativeWin32 {
		platformEndWindowResize(blurEnabled, isDark)
	}
	r.resizing = false
	r.dir = resizeNone
	r.nativeWin32 = false
	r.canMoveGLFW = false
}

// extractGLFWWindow safely accesses Fyne's internal *glfw.Window pointer via reflection.
func extractGLFWWindow(win fyne.Window) (reflect.Value, bool) {
	defer func() { _ = recover() }()

	if win == nil {
		return reflect.Value{}, false
	}
	rv := reflect.ValueOf(win)
	if !rv.IsValid() || rv.Kind() != reflect.Ptr || rv.IsNil() {
		return reflect.Value{}, false
	}
	st := rv.Elem()
	if !st.IsValid() || st.Kind() != reflect.Struct {
		return reflect.Value{}, false
	}

	field := st.FieldByName("viewport")
	if !field.IsValid() || field.Kind() != reflect.Ptr {
		field = reflect.Value{}
		stType := st.Type()
		for i := 0; i < st.NumField(); i++ {
			f := st.Field(i)
			if f.Kind() == reflect.Ptr && strings.Contains(stType.Field(i).Type.String(), "glfw.Window") {
				field = f
				break
			}
		}
	}

	if !field.IsValid() || !field.CanAddr() || field.Kind() != reflect.Ptr {
		return reflect.Value{}, false
	}

	accessible := reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem()
	if !accessible.IsValid() || accessible.IsNil() {
		return reflect.Value{}, false
	}
	return accessible, true
}

func ensureGLFWWindowResizable(glfwWin reflect.Value) {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("SetAttrib")
	if !m.IsValid() || m.Type().NumIn() != 2 {
		return
	}
	t0 := m.Type().In(0)
	t1 := m.Type().In(1)
	var a0, a1 reflect.Value
	switch t0.Kind() {
	case reflect.Int, reflect.Int32, reflect.Int64:
		a0 = reflect.ValueOf(int64(glfwResizableAttrib)).Convert(t0)
	default:
		return
	}
	switch t1.Kind() {
	case reflect.Int, reflect.Int32, reflect.Int64:
		a1 = reflect.ValueOf(int64(1)).Convert(t1)
	case reflect.Bool:
		a1 = reflect.ValueOf(true).Convert(t1)
	default:
		return
	}
	m.Call([]reflect.Value{a0, a1})
}

func hasGLFWTransparentFramebuffer(glfwWin reflect.Value) bool {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("GetAttrib")
	if !m.IsValid() || m.Type().NumIn() != 1 || m.Type().NumOut() != 1 {
		return false
	}
	argType := m.Type().In(0)
	var arg reflect.Value
	switch argType.Kind() {
	case reflect.Int, reflect.Int32, reflect.Int64:
		arg = reflect.ValueOf(int64(glfwTransparentFramebufferAttrib)).Convert(argType)
	default:
		return false
	}
	out := m.Call([]reflect.Value{arg})
	if len(out) != 1 || !out[0].IsValid() {
		return false
	}
	switch out[0].Kind() {
	case reflect.Int, reflect.Int32, reflect.Int64:
		return out[0].Int() == 1
	case reflect.Bool:
		return out[0].Bool()
	default:
		return false
	}
}

func setGLFWWindowOpacity(glfwWin reflect.Value, opacity float64) {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("SetOpacity")
	if !m.IsValid() || m.Type().NumIn() != 1 {
		return
	}

	switch m.Type().In(0).Kind() {
	case reflect.Float32:
		m.Call([]reflect.Value{reflect.ValueOf(float32(opacity))})
	case reflect.Float64:
		m.Call([]reflect.Value{reflect.ValueOf(opacity)})
	}
}

func getGLFWWindowPos(glfwWin reflect.Value) (int, int, bool) {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("GetPos")
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 2 {
		return 0, 0, false
	}
	out := m.Call(nil)
	if len(out) != 2 || out[0].Kind() != reflect.Int || out[1].Kind() != reflect.Int {
		return 0, 0, false
	}
	return int(out[0].Int()), int(out[1].Int()), true
}

func setGLFWWindowPos(glfwWin reflect.Value, x, y int) {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("SetPos")
	if !m.IsValid() || m.Type().NumIn() != 2 {
		return
	}
	if m.Type().In(0).Kind() == reflect.Int && m.Type().In(1).Kind() == reflect.Int {
		m.Call([]reflect.Value{reflect.ValueOf(x), reflect.ValueOf(y)})
	}
}

func getGLFWWindowSize(glfwWin reflect.Value) (int, int, bool) {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("GetSize")
	if !m.IsValid() || m.Type().NumIn() != 0 || m.Type().NumOut() != 2 {
		return 0, 0, false
	}
	out := m.Call(nil)
	if len(out) != 2 || out[0].Kind() != reflect.Int || out[1].Kind() != reflect.Int {
		return 0, 0, false
	}
	return int(out[0].Int()), int(out[1].Int()), true
}

func setGLFWWindowSize(glfwWin reflect.Value, width, height int) {
	defer func() { _ = recover() }()

	m := glfwWin.MethodByName("SetSize")
	if !m.IsValid() || m.Type().NumIn() != 2 {
		return
	}
	if m.Type().In(0).Kind() == reflect.Int && m.Type().In(1).Kind() == reflect.Int {
		m.Call([]reflect.Value{reflect.ValueOf(width), reflect.ValueOf(height)})
	}
}

func glfwScreenCoordScale(win fyne.Window, glfwWin reflect.Value) (float64, float64) {
	defer func() { _ = recover() }()

	canvasSz := win.Canvas().Size()
	if canvasSz.Width > 1 && canvasSz.Height > 1 {
		if gw, gh, ok := getGLFWWindowSize(glfwWin); ok && gw > 1 && gh > 1 {
			return float64(gw) / float64(canvasSz.Width), float64(gh) / float64(canvasSz.Height)
		}
	}
	sc := float64(win.Canvas().Scale())
	if sc <= 0 {
		sc = 1.0
	}
	return sc, sc
}
