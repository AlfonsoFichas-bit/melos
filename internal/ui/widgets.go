package ui

import (
	"image"
	"image/color"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// --- IconButton: borderless theme-aware vector button with subtle hover highlight ---

type iconButton struct {
	widget.BaseWidget

	iconGetter   func(*IconSet) fyne.Resource
	btnSize      fyne.Size
	iconSize     fyne.Size
	cornerRadius float32
	onTapped     func()

	hovered bool
}

func newIconButton(iconGetter func(*IconSet) fyne.Resource, btnSize, iconSize fyne.Size, onTapped func()) *iconButton {
	b := &iconButton{
		iconGetter:   iconGetter,
		btnSize:      btnSize,
		iconSize:     iconSize,
		cornerRadius: 7,
		onTapped:     onTapped,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *iconButton) SetIconGetter(fn func(*IconSet) fyne.Resource) {
	b.iconGetter = fn
	b.Refresh()
}

func (b *iconButton) currentResource() fyne.Resource {
	if b.iconGetter == nil {
		return nil
	}
	return b.iconGetter(ActiveIcons())
}

func (b *iconButton) Tapped(_ *fyne.PointEvent) {
	if b.onTapped != nil {
		b.onTapped()
	}
}

func (b *iconButton) MouseIn(_ *desktop.MouseEvent) {
	b.hovered = true
	b.Refresh()
}

func (b *iconButton) MouseMoved(_ *desktop.MouseEvent) {}

func (b *iconButton) MouseOut() {
	b.hovered = false
	b.Refresh()
}

func (b *iconButton) Cursor() desktop.Cursor {
	return desktop.PointerCursor
}

func (b *iconButton) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = b.cornerRadius
	img := canvas.NewImageFromResource(b.currentResource())
	img.FillMode = canvas.ImageFillContain
	img.ScaleMode = canvas.ImageScaleSmooth

	return &iconButtonRenderer{
		btn:     b,
		bg:      bg,
		img:     img,
		objects: []fyne.CanvasObject{bg, img},
	}
}

type iconButtonRenderer struct {
	btn     *iconButton
	bg      *canvas.Rectangle
	img     *canvas.Image
	objects []fyne.CanvasObject
}

func (r *iconButtonRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))

	iw := r.btn.iconSize.Width
	ih := r.btn.iconSize.Height
	r.img.Resize(fyne.NewSize(iw, ih))
	r.img.Move(fyne.NewPos((size.Width-iw)/2, (size.Height-ih)/2))
}

func (r *iconButtonRenderer) MinSize() fyne.Size {
	return r.btn.btnSize
}

func (r *iconButtonRenderer) Refresh() {
	p := ActivePalette()
	if r.btn.hovered {
		r.bg.FillColor = p.BtnHover
	} else {
		r.bg.FillColor = color.Transparent
	}
	res := r.btn.currentResource()
	if r.img.Resource != res {
		r.img.Resource = res
	}
	r.bg.Refresh()
	r.img.Refresh()
}

func (r *iconButtonRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *iconButtonRenderer) Destroy()                     {}

// --- FooterButton: clean flat icon + label button for Open Files / Clear Queue ---

type footerButton struct {
	widget.BaseWidget

	label      string
	iconGetter func(*IconSet) fyne.Resource
	onTapped   func()
	hovered    bool
	dimmed     bool
}

func newFooterButton(label string, iconGetter func(*IconSet) fyne.Resource, onTapped func()) *footerButton {
	b := &footerButton{
		label:      label,
		iconGetter: iconGetter,
		onTapped:   onTapped,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *footerButton) SetDimmed(dimmed bool) {
	if b.dimmed == dimmed {
		return
	}
	b.dimmed = dimmed
	b.Refresh()
}

func (b *footerButton) SetLabel(label string) {
	if b.label == label {
		return
	}
	b.label = label
	b.Refresh()
}

func (b *footerButton) Tapped(_ *fyne.PointEvent) {
	if b.onTapped != nil {
		b.onTapped()
	}
}

func (b *footerButton) MouseIn(_ *desktop.MouseEvent) {
	b.hovered = true
	b.Refresh()
}

func (b *footerButton) MouseMoved(_ *desktop.MouseEvent) {}

func (b *footerButton) MouseOut() {
	b.hovered = false
	b.Refresh()
}

func (b *footerButton) Cursor() desktop.Cursor {
	return desktop.PointerCursor
}

func (b *footerButton) CreateRenderer() fyne.WidgetRenderer {
	p := ActivePalette()
	bg := canvas.NewRectangle(color.Transparent)
	bg.CornerRadius = 6

	img := canvas.NewImageFromResource(b.iconGetter(ActiveIcons()))
	img.FillMode = canvas.ImageFillContain
	img.ScaleMode = canvas.ImageScaleSmooth

	txt := canvas.NewText(b.label, p.TextPrimary)
	txt.TextSize = 14

	return &footerButtonRenderer{
		btn:     b,
		bg:      bg,
		img:     img,
		txt:     txt,
		objects: []fyne.CanvasObject{bg, img, txt},
	}
}

type footerButtonRenderer struct {
	btn     *footerButton
	bg      *canvas.Rectangle
	img     *canvas.Image
	txt     *canvas.Text
	objects []fyne.CanvasObject
}

func (r *footerButtonRenderer) MinSize() fyne.Size {
	ts := fyne.MeasureText(r.btn.label, r.txt.TextSize, r.txt.TextStyle)
	return fyne.NewSize(10+18+8+ts.Width+10, 32)
}

func (r *footerButtonRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))

	const iconDim float32 = 18
	r.img.Resize(fyne.NewSize(iconDim, iconDim))
	r.img.Move(fyne.NewPos(10, (size.Height-iconDim)/2))

	ts := fyne.MeasureText(r.txt.Text, r.txt.TextSize, r.txt.TextStyle)
	r.txt.Resize(ts)
	r.txt.Move(fyne.NewPos(10+iconDim+8, (size.Height-ts.Height)/2))
}

func (r *footerButtonRenderer) Refresh() {
	p := ActivePalette()
	if r.btn.hovered && !r.btn.dimmed {
		r.bg.FillColor = p.BtnHover
	} else {
		r.bg.FillColor = color.Transparent
	}
	if r.btn.dimmed {
		r.txt.Color = p.TextMuted
		r.img.Translucency = 0.5
	} else {
		r.txt.Color = p.TextPrimary
		r.img.Translucency = 0
	}
	res := r.btn.iconGetter(ActiveIcons())
	if r.img.Resource != res {
		r.img.Resource = res
	}
	r.txt.Text = r.btn.label
	r.bg.Refresh()
	r.txt.Refresh()
	r.img.Refresh()
}

func (r *footerButtonRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *footerButtonRenderer) Destroy()                     {}

// --- Dynamic theme overrides for seamless embedded inputs & edge-to-edge list ---

type borderlessInputTheme struct{}

func (t *borderlessInputTheme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameInputBackground, theme.ColorNameInputBorder, theme.ColorNameFocus:
		return color.Transparent
	default:
		return CurrentTheme().Color(name, v)
	}
}

func (t *borderlessInputTheme) Font(s fyne.TextStyle) fyne.Resource {
	return CurrentTheme().Font(s)
}

func (t *borderlessInputTheme) Icon(n fyne.ThemeIconName) fyne.Resource {
	return CurrentTheme().Icon(n)
}

func (t *borderlessInputTheme) Size(name fyne.ThemeSizeName) float32 {
	if name == theme.SizeNameInputBorder {
		return 0
	}
	return CurrentTheme().Size(name)
}

type transparentListTheme struct{}

func (t *transparentListTheme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameSelection, theme.ColorNameHover, theme.ColorNameFocus:
		return color.Transparent
	default:
		return CurrentTheme().Color(name, v)
	}
}

func (t *transparentListTheme) Font(s fyne.TextStyle) fyne.Resource {
	return CurrentTheme().Font(s)
}

func (t *transparentListTheme) Icon(n fyne.ThemeIconName) fyne.Resource {
	return CurrentTheme().Icon(n)
}

func (t *transparentListTheme) Size(name fyne.ThemeSizeName) float32 {
	return CurrentTheme().Size(name)
}

// --- SearchBox: rounded input with leading magnifying glass & trailing clear ---

type focusableEntry struct {
	widget.Entry
	onFocusChanged func(bool)
}

func newFocusableEntry(placeholder string, onFocusChanged func(bool)) *focusableEntry {
	e := &focusableEntry{onFocusChanged: onFocusChanged}
	e.PlaceHolder = placeholder
	e.ExtendBaseWidget(e)
	return e
}

func (e *focusableEntry) FocusGained() {
	e.Entry.FocusGained()
	if e.onFocusChanged != nil {
		e.onFocusChanged(true)
	}
}

func (e *focusableEntry) FocusLost() {
	e.Entry.FocusLost()
	if e.onFocusChanged != nil {
		e.onFocusChanged(false)
	}
}

type searchBox struct {
	widget.BaseWidget

	entry     *focusableEntry
	clearBtn  *iconButton
	bg        *canvas.Rectangle
	onChanged func(string)
	focused   bool
}

func newSearchBox(placeholder string, onChanged func(string)) *searchBox {
	p := ActivePalette()
	sb := &searchBox{
		onChanged: onChanged,
	}

	sb.entry = newFocusableEntry(placeholder, func(focused bool) {
		sb.focused = focused
		sb.Refresh()
	})
	sb.clearBtn = newIconButton(func(ic *IconSet) fyne.Resource { return ic.ClearSearch }, fyne.NewSize(22, 22), fyne.NewSize(15, 15), func() {
		sb.entry.SetText("")
	})
	sb.clearBtn.Hide()

	sb.entry.OnChanged = func(text string) {
		if text != "" {
			sb.clearBtn.Show()
		} else {
			sb.clearBtn.Hide()
		}
		if sb.onChanged != nil {
			sb.onChanged(text)
		}
	}

	sb.bg = canvas.NewRectangle(p.SearchBG)
	sb.bg.CornerRadius = 5
	sb.bg.StrokeColor = p.SearchBorder
	sb.bg.StrokeWidth = 1

	sb.ExtendBaseWidget(sb)
	return sb
}

func (s *searchBox) Entry() *focusableEntry {
	return s.entry
}

func (s *searchBox) SetText(text string) {
	s.entry.SetText(text)
}

func (s *searchBox) SetPlaceHolder(text string) {
	s.entry.SetPlaceHolder(text)
}

func (s *searchBox) CreateRenderer() fyne.WidgetRenderer {
	searchImg := canvas.NewImageFromResource(ActiveIcons().Search)
	searchImg.FillMode = canvas.ImageFillContain
	searchImg.ScaleMode = canvas.ImageScaleSmooth

	themedEntry := container.NewThemeOverride(s.entry, &borderlessInputTheme{})

	return &searchBoxRenderer{
		sb:      s,
		bg:      s.bg,
		icon:    searchImg,
		entry:   themedEntry,
		clear:   s.clearBtn,
		objects: []fyne.CanvasObject{s.bg, searchImg, themedEntry, s.clearBtn},
	}
}

type searchBoxRenderer struct {
	sb      *searchBox
	bg      *canvas.Rectangle
	icon    *canvas.Image
	entry   fyne.CanvasObject
	clear   *iconButton
	objects []fyne.CanvasObject
}

func (r *searchBoxRenderer) MinSize() fyne.Size {
	return fyne.NewSize(180, 32)
}

func (r *searchBoxRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))

	const iconSize float32 = 16
	r.icon.Resize(fyne.NewSize(iconSize, iconSize))
	r.icon.Move(fyne.NewPos(9, (size.Height-iconSize)/2))

	const clearSize float32 = 20
	r.clear.Resize(fyne.NewSize(clearSize, clearSize))
	r.clear.Move(fyne.NewPos(size.Width-clearSize-5, (size.Height-clearSize)/2))

	entryX := float32(27)
	entryW := size.Width - entryX - clearSize - 6
	if entryW < 40 {
		entryW = 40
	}
	eh := r.entry.MinSize().Height
	if eh > size.Height+2 {
		eh = size.Height + 2
	}
	r.entry.Resize(fyne.NewSize(entryW, eh))
	r.entry.Move(fyne.NewPos(entryX, (size.Height-eh)/2))
}

func (r *searchBoxRenderer) Refresh() {
	p := ActivePalette()
	r.bg.FillColor = p.SearchBG
	if r.sb.focused {
		r.bg.StrokeColor = p.SearchFocus
	} else {
		r.bg.StrokeColor = p.SearchBorder
	}
	res := ActiveIcons().Search
	if r.icon.Resource != res {
		r.icon.Resource = res
	}
	r.bg.Refresh()
	r.icon.Refresh()
	r.clear.Refresh()
	r.sb.entry.Refresh()
	r.entry.Refresh()
}

func (r *searchBoxRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *searchBoxRenderer) Destroy()                     {}

// --- SeekBar: sleek pill-shaped orange progress & scrub bar matching docs/screenshot.png ---

type seekBar struct {
	widget.BaseWidget

	progress float64 // [0, 1]
	dragging bool
	hovered  bool
	enabled  bool

	onScrub func(fraction float64)
	onSeek  func(fraction float64)
}

func newSeekBar(onScrub, onSeek func(float64)) *seekBar {
	s := &seekBar{
		onScrub: onScrub,
		onSeek:  onSeek,
	}
	s.ExtendBaseWidget(s)
	return s
}

func (s *seekBar) SetEnabled(enabled bool) {
	s.enabled = enabled
	if !enabled {
		s.progress = 0
		s.dragging = false
	}
	s.Refresh()
}

func (s *seekBar) SetProgress(fraction float64) {
	if s.dragging {
		return
	}
	next := clamp01(fraction)
	if math.Abs(next-s.progress) < 0.0004 {
		return
	}
	s.progress = next
	s.Refresh()
}

func (s *seekBar) fractionAtX(x float32) float64 {
	w := s.Size().Width
	if w <= 1 {
		return 0
	}
	f := clamp01(float64(x / w))
	if f > 0.998 {
		f = 0.998
	}
	return f
}

func (s *seekBar) Tapped(ev *fyne.PointEvent) {
	if !s.enabled {
		return
	}
	f := s.fractionAtX(ev.Position.X)
	s.progress = f
	s.Refresh()
	if s.onSeek != nil {
		s.onSeek(f)
	}
}

func (s *seekBar) Dragged(ev *fyne.DragEvent) {
	if !s.enabled {
		return
	}
	s.dragging = true
	f := s.fractionAtX(ev.Position.X)
	s.progress = f
	s.Refresh()
	if s.onScrub != nil {
		s.onScrub(f)
	}
}

func (s *seekBar) DragEnd() {
	if !s.enabled || !s.dragging {
		return
	}
	s.dragging = false
	f := s.progress
	s.Refresh()
	if s.onSeek != nil {
		s.onSeek(f)
	}
}

func (s *seekBar) MouseIn(_ *desktop.MouseEvent) {
	s.hovered = true
	s.Refresh()
}

func (s *seekBar) MouseMoved(_ *desktop.MouseEvent) {}

func (s *seekBar) MouseOut() {
	s.hovered = false
	s.Refresh()
}

func (s *seekBar) Cursor() desktop.Cursor {
	if s.enabled {
		return desktop.PointerCursor
	}
	return desktop.DefaultCursor
}

func (s *seekBar) CreateRenderer() fyne.WidgetRenderer {
	p := ActivePalette()

	track := canvas.NewRectangle(p.TrackBG)
	track.StrokeColor = p.TrackBorder
	track.StrokeWidth = 1
	track.CornerRadius = 3.5

	fill := canvas.NewRectangle(p.Accent)
	fill.StrokeColor = p.AccentBorder
	fill.StrokeWidth = 1
	fill.CornerRadius = 3.5

	// Flat right cap + crisp vertical seam matching docs/screenshot.png when partially filled
	fillSquareRight := canvas.NewRectangle(p.Accent)
	fillTopEdge := canvas.NewRectangle(p.AccentBorder)
	fillBotEdge := canvas.NewRectangle(p.AccentBorder)
	fillSeam := canvas.NewRectangle(p.AccentBorder)

	return &seekBarRenderer{
		bar:             s,
		track:           track,
		fill:            fill,
		fillSquareRight: fillSquareRight,
		fillTopEdge:     fillTopEdge,
		fillBotEdge:     fillBotEdge,
		fillSeam:        fillSeam,
		objects:         []fyne.CanvasObject{track, fill, fillSquareRight, fillTopEdge, fillBotEdge, fillSeam},
	}
}

type seekBarRenderer struct {
	bar             *seekBar
	track           *canvas.Rectangle
	fill            *canvas.Rectangle
	fillSquareRight *canvas.Rectangle
	fillTopEdge     *canvas.Rectangle
	fillBotEdge     *canvas.Rectangle
	fillSeam        *canvas.Rectangle
	objects         []fyne.CanvasObject
}

func (r *seekBarRenderer) MinSize() fyne.Size {
	return fyne.NewSize(100, 22)
}

func (r *seekBarRenderer) Layout(size fyne.Size) {
	barH := float32(7)
	if r.bar.enabled && (r.bar.hovered || r.bar.dragging) {
		barH = 8.5
	}
	rad := barH / 2
	y := (size.Height - barH) / 2

	r.track.CornerRadius = rad
	r.track.Resize(fyne.NewSize(size.Width, barH))
	r.track.Move(fyne.NewPos(0, y))

	fillW := float32(r.bar.progress) * size.Width
	if fillW <= 0.5 || !r.bar.enabled {
		r.fill.Hide()
		r.fillSquareRight.Hide()
		r.fillTopEdge.Hide()
		r.fillBotEdge.Hide()
		r.fillSeam.Hide()
		return
	}

	if fillW < barH {
		fillW = barH
	}
	if fillW > size.Width {
		fillW = size.Width
	}

	r.fill.Show()
	r.fill.CornerRadius = rad
	r.fill.Resize(fyne.NewSize(fillW, barH))
	r.fill.Move(fyne.NewPos(0, y))

	// Flatten the right boundary with a crisp vertical seam until nearly full, matching docs/screenshot.png
	if fillW > barH+2 && fillW < size.Width-rad {
		capW := rad
		capX := fillW - capW

		r.fillSquareRight.Show()
		r.fillSquareRight.Resize(fyne.NewSize(capW, barH-2))
		r.fillSquareRight.Move(fyne.NewPos(capX, y+1))

		r.fillTopEdge.Show()
		r.fillTopEdge.Resize(fyne.NewSize(capW, 1))
		r.fillTopEdge.Move(fyne.NewPos(capX, y))

		r.fillBotEdge.Show()
		r.fillBotEdge.Resize(fyne.NewSize(capW, 1))
		r.fillBotEdge.Move(fyne.NewPos(capX, y+barH-1))

		r.fillSeam.Show()
		r.fillSeam.Resize(fyne.NewSize(1, barH))
		r.fillSeam.Move(fyne.NewPos(fillW-1, y))
	} else {
		r.fillSquareRight.Hide()
		r.fillTopEdge.Hide()
		r.fillBotEdge.Hide()
		r.fillSeam.Hide()
	}
}

func (r *seekBarRenderer) Refresh() {
	p := ActivePalette()
	r.track.FillColor = p.TrackBG
	r.track.StrokeColor = p.TrackBorder
	r.fill.FillColor = p.Accent
	r.fill.StrokeColor = p.AccentBorder
	r.fillSquareRight.FillColor = p.Accent
	r.fillTopEdge.FillColor = p.AccentBorder
	r.fillBotEdge.FillColor = p.AccentBorder
	r.fillSeam.FillColor = p.AccentBorder

	r.Layout(r.bar.Size())
	r.track.Refresh()
	r.fill.Refresh()
	r.fillSquareRight.Refresh()
	r.fillTopEdge.Refresh()
	r.fillBotEdge.Refresh()
	r.fillSeam.Refresh()
}

func (r *seekBarRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *seekBarRenderer) Destroy()                     {}

// --- EqualizerIndicator: 3-bar warm orange mini equalizer for the active track ---

type equalizerIndicator struct {
	widget.BaseWidget

	active bool
	levels [3]float32 // normalized [0.0, 1.0] per bar
}

func newEqualizerIndicator() *equalizerIndicator {
	eq := &equalizerIndicator{
		levels: [3]float32{0.24, 0.12, 0.19},
	}
	eq.ExtendBaseWidget(eq)
	return eq
}

func (e *equalizerIndicator) SetActiveAndLevels(active bool, levels [3]float32) {
	changed := e.active != active
	if active {
		for i := 0; i < 3; i++ {
			if math.Abs(float64(e.levels[i]-levels[i])) > 0.003 {
				changed = true
				break
			}
		}
	}
	if !changed {
		return
	}
	e.active = active
	e.levels = levels
	e.Refresh()
}

func (e *equalizerIndicator) CreateRenderer() fyne.WidgetRenderer {
	p := ActivePalette()
	bars := [3]*canvas.Rectangle{
		canvas.NewRectangle(p.Accent),
		canvas.NewRectangle(p.Accent),
		canvas.NewRectangle(p.Accent),
	}
	for _, b := range bars {
		b.CornerRadius = 0.8
	}
	return &equalizerRenderer{
		eq:      e,
		bars:    bars,
		objects: []fyne.CanvasObject{bars[0], bars[1], bars[2]},
	}
}

type equalizerRenderer struct {
	eq      *equalizerIndicator
	bars    [3]*canvas.Rectangle
	objects []fyne.CanvasObject
}

func (r *equalizerRenderer) MinSize() fyne.Size {
	return fyne.NewSize(18, 14)
}

func (r *equalizerRenderer) Layout(size fyne.Size) {
	if !r.eq.active {
		for _, b := range r.bars {
			b.Hide()
		}
		return
	}

	const barW float32 = 4.5
	const gap float32 = 1.9
	const minH float32 = 2.6
	spanH := size.Height - minH
	if spanH < 2 {
		spanH = 2
	}

	for i, b := range r.bars {
		b.Show()
		lv := r.eq.levels[i]
		if lv < 0 {
			lv = 0
		} else if lv > 1 {
			lv = 1
		}
		h := minH + lv*spanH
		x := float32(i) * (barW + gap)
		b.Resize(fyne.NewSize(barW, h))
		b.Move(fyne.NewPos(x, size.Height-h))
	}
}

func (r *equalizerRenderer) Refresh() {
	p := ActivePalette()
	for _, b := range r.bars {
		if b.FillColor != p.Accent {
			b.FillColor = p.Accent
		}
	}
	r.Layout(r.eq.Size())
	for _, b := range r.bars {
		b.Refresh()
	}
}

func (r *equalizerRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *equalizerRenderer) Destroy()                     {}

// --- TrackRow: pixel-accurate edge-to-edge playlist row item ---

type trackRow struct {
	widget.BaseWidget

	queueIdx int
	title    string
	artist   string
	thumb    image.Image
	active   bool
	hovered  bool
	eq       *equalizerIndicator

	onPrimaryTap   func(queueIdx int)
	onSecondaryTap func(queueIdx int, pos fyne.Position)
}

func newTrackRow(onPrimaryTap func(queueIdx int), onSecondaryTap func(queueIdx int, pos fyne.Position)) *trackRow {
	thumb, _ := DefaultArtwork()
	row := &trackRow{
		queueIdx:       -1,
		thumb:          thumb,
		eq:             newEqualizerIndicator(),
		onPrimaryTap:   onPrimaryTap,
		onSecondaryTap: onSecondaryTap,
	}
	row.ExtendBaseWidget(row)
	return row
}

func (r *trackRow) Update(queueIdx int, title, artist string, thumb image.Image, active bool, levels [3]float32) {
	if r.queueIdx != queueIdx {
		r.hovered = false
	}
	r.queueIdx = queueIdx
	r.title = title
	r.artist = artist
	if thumb != nil {
		r.thumb = thumb
	} else {
		r.thumb, _ = DefaultArtwork()
	}
	r.active = active
	r.eq.SetActiveAndLevels(active, levels)
	r.Refresh()
}

func (r *trackRow) UpdateEqualizerOnly(levels [3]float32) {
	if r.active {
		r.eq.SetActiveAndLevels(true, levels)
	}
}

func (r *trackRow) Tapped(_ *fyne.PointEvent) {
	if r.onPrimaryTap != nil && r.queueIdx >= 0 {
		r.onPrimaryTap(r.queueIdx)
	}
}

func (r *trackRow) TappedSecondary(ev *fyne.PointEvent) {
	if r.onSecondaryTap != nil && r.queueIdx >= 0 {
		r.onSecondaryTap(r.queueIdx, ev.AbsolutePosition)
	}
}

func (r *trackRow) MouseIn(_ *desktop.MouseEvent) {
	r.hovered = true
	r.Refresh()
}

func (r *trackRow) MouseMoved(_ *desktop.MouseEvent) {}

func (r *trackRow) MouseOut() {
	r.hovered = false
	r.Refresh()
}

func (r *trackRow) Cursor() desktop.Cursor {
	return desktop.PointerCursor
}

func (r *trackRow) CreateRenderer() fyne.WidgetRenderer {
	p := ActivePalette()
	bg := canvas.NewRectangle(color.Transparent)

	img := canvas.NewImageFromImage(r.thumb)
	img.FillMode = canvas.ImageFillContain
	img.ScaleMode = canvas.ImageScaleSmooth

	titleTxt := canvas.NewText("", p.TextPrimary)
	titleTxt.TextSize = 14.5

	artistTxt := canvas.NewText("", p.TextSecondary)
	artistTxt.TextSize = 12.5

	return &trackRowRenderer{
		row:       r,
		bg:        bg,
		img:       img,
		titleTxt:  titleTxt,
		artistTxt: artistTxt,
		eq:        r.eq,
		objects:   []fyne.CanvasObject{bg, img, titleTxt, artistTxt, r.eq},
	}
}

type trackRowRenderer struct {
	row       *trackRow
	bg        *canvas.Rectangle
	img       *canvas.Image
	titleTxt  *canvas.Text
	artistTxt *canvas.Text
	eq        *equalizerIndicator
	objects   []fyne.CanvasObject
}

func (r *trackRowRenderer) MinSize() fyne.Size {
	return fyne.NewSize(220, 60)
}

func (r *trackRowRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))

	const padX float32 = 14
	const thumbDim float32 = 46 // includes baked subtle shadow margin -> ~41px visual art
	r.img.Resize(fyne.NewSize(thumbDim, thumbDim))
	r.img.Move(fyne.NewPos(padX, (size.Height-thumbDim)/2))

	eqSize := r.eq.MinSize()
	r.eq.Resize(eqSize)
	r.eq.Move(fyne.NewPos(size.Width-18-eqSize.Width, (size.Height-eqSize.Height)/2+1))

	textX := padX + thumbDim + 12
	rightInset := float32(16)
	if r.row.active {
		rightInset = 18 + eqSize.Width + 12
	}
	availW := size.Width - textX - rightInset
	if availW < 40 {
		availW = 40
	}

	newTitle := truncateText(r.row.title, r.titleTxt.TextSize, r.titleTxt.TextStyle, availW)
	if r.titleTxt.Text != newTitle {
		r.titleTxt.Text = newTitle
		r.titleTxt.Refresh()
	}
	newArtist := truncateText(r.row.artist, r.artistTxt.TextSize, r.artistTxt.TextStyle, availW)
	if r.artistTxt.Text != newArtist {
		r.artistTxt.Text = newArtist
		r.artistTxt.Refresh()
	}

	tSize := fyne.MeasureText(r.titleTxt.Text, r.titleTxt.TextSize, r.titleTxt.TextStyle)
	aSize := fyne.MeasureText(r.artistTxt.Text, r.artistTxt.TextSize, r.artistTxt.TextStyle)
	totalTextH := tSize.Height + 2.5 + aSize.Height
	topY := (size.Height - totalTextH) / 2

	r.titleTxt.Resize(fyne.NewSize(availW, tSize.Height))
	r.titleTxt.Move(fyne.NewPos(textX, topY))

	r.artistTxt.Resize(fyne.NewSize(availW, aSize.Height))
	r.artistTxt.Move(fyne.NewPos(textX, topY+tSize.Height+2.5))
}

func (r *trackRowRenderer) Refresh() {
	p := ActivePalette()
	switch {
	case r.row.active:
		r.bg.FillColor = p.RowActive
	case r.row.hovered:
		r.bg.FillColor = p.RowHover
	default:
		r.bg.FillColor = color.Transparent
	}

	r.titleTxt.Color = p.TextPrimary
	r.artistTxt.Color = p.TextSecondary

	if r.img.Image != r.row.thumb {
		r.img.Image = r.row.thumb
		r.img.Refresh()
	}

	r.eq.Refresh()
	r.Layout(r.row.Size())

	r.bg.Refresh()
	r.titleTxt.Refresh()
	r.artistTxt.Refresh()
}

func (r *trackRowRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *trackRowRenderer) Destroy()                     {}

// --- PlayerBackdrop & ToolbarBackdrop: surfaces supporting wheel volume, context menu & borderless window drag ---

type playerBackdrop struct {
	widget.BaseWidget
	onScroll       func(deltaY float32)
	onSecondaryTap func(pos fyne.Position)
	onDrag         func(ev *fyne.DragEvent)
	onDragEnd      func()
}

func newPlayerBackdrop(
	onScroll func(float32),
	onSecondaryTap func(fyne.Position),
	onDrag func(*fyne.DragEvent),
	onDragEnd func(),
) *playerBackdrop {
	b := &playerBackdrop{
		onScroll:       onScroll,
		onSecondaryTap: onSecondaryTap,
		onDrag:         onDrag,
		onDragEnd:      onDragEnd,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *playerBackdrop) Scrolled(ev *fyne.ScrollEvent) {
	if b.onScroll != nil && ev.Scrolled.DY != 0 {
		b.onScroll(ev.Scrolled.DY)
	}
}

func (b *playerBackdrop) TappedSecondary(ev *fyne.PointEvent) {
	if b.onSecondaryTap != nil {
		b.onSecondaryTap(ev.AbsolutePosition)
	}
}

func (b *playerBackdrop) Dragged(ev *fyne.DragEvent) {
	if b.onDrag != nil {
		b.onDrag(ev)
	}
}

func (b *playerBackdrop) DragEnd() {
	if b.onDragEnd != nil {
		b.onDragEnd()
	}
}

func (b *playerBackdrop) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(ActivePalette().PlayerBG)
	return &playerBackdropRenderer{
		bg:      bg,
		objects: []fyne.CanvasObject{bg},
	}
}

type playerBackdropRenderer struct {
	bg      *canvas.Rectangle
	objects []fyne.CanvasObject
}

func (r *playerBackdropRenderer) MinSize() fyne.Size { return fyne.NewSize(0, 0) }
func (r *playerBackdropRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))
}
func (r *playerBackdropRenderer) Refresh() {
	r.bg.FillColor = ActivePalette().PlayerBG
	r.bg.Refresh()
}
func (r *playerBackdropRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *playerBackdropRenderer) Destroy()                     {}

type toolbarBackdrop struct {
	widget.BaseWidget
	onDrag    func(ev *fyne.DragEvent)
	onDragEnd func()
}

func newToolbarBackdrop(onDrag func(*fyne.DragEvent), onDragEnd func()) *toolbarBackdrop {
	b := &toolbarBackdrop{
		onDrag:    onDrag,
		onDragEnd: onDragEnd,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *toolbarBackdrop) Dragged(ev *fyne.DragEvent) {
	if b.onDrag != nil {
		b.onDrag(ev)
	}
}

func (b *toolbarBackdrop) DragEnd() {
	if b.onDragEnd != nil {
		b.onDragEnd()
	}
}

func (b *toolbarBackdrop) CreateRenderer() fyne.WidgetRenderer {
	bg := canvas.NewRectangle(ActivePalette().ToolbarBG)
	return &toolbarBackdropRenderer{
		bg:      bg,
		objects: []fyne.CanvasObject{bg},
	}
}

type toolbarBackdropRenderer struct {
	bg      *canvas.Rectangle
	objects []fyne.CanvasObject
}

func (r *toolbarBackdropRenderer) MinSize() fyne.Size { return fyne.NewSize(0, 0) }
func (r *toolbarBackdropRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))
}
func (r *toolbarBackdropRenderer) Refresh() {
	r.bg.FillColor = ActivePalette().ToolbarBG
	r.bg.Refresh()
}
func (r *toolbarBackdropRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *toolbarBackdropRenderer) Destroy()                     {}

// --- SplitDivider: 1px hairline visually, 9px draggable resize handle ---

type splitDivider struct {
	widget.BaseWidget

	hovered  bool
	dragging bool

	onDragDelta func(dx float32)
	onDragEnd   func()
	onDoubleTap func()
}

func newSplitDivider(onDragDelta func(float32), onDragEnd, onDoubleTap func()) *splitDivider {
	d := &splitDivider{
		onDragDelta: onDragDelta,
		onDragEnd:   onDragEnd,
		onDoubleTap: onDoubleTap,
	}
	d.ExtendBaseWidget(d)
	return d
}

func (d *splitDivider) DoubleTapped(_ *fyne.PointEvent) {
	if d.onDoubleTap != nil {
		d.onDoubleTap()
	}
}

func (d *splitDivider) Dragged(ev *fyne.DragEvent) {
	d.dragging = true
	if d.onDragDelta != nil && ev.Dragged.DX != 0 {
		d.onDragDelta(ev.Dragged.DX)
	}
	d.Refresh()
}

func (d *splitDivider) DragEnd() {
	d.dragging = false
	d.Refresh()
	if d.onDragEnd != nil {
		d.onDragEnd()
	}
}

func (d *splitDivider) MouseIn(_ *desktop.MouseEvent) {
	d.hovered = true
	d.Refresh()
}

func (d *splitDivider) MouseMoved(_ *desktop.MouseEvent) {}

func (d *splitDivider) MouseOut() {
	d.hovered = false
	d.Refresh()
}

func (d *splitDivider) Cursor() desktop.Cursor {
	return desktop.HResizeCursor
}

func (d *splitDivider) CreateRenderer() fyne.WidgetRenderer {
	line := canvas.NewRectangle(ActivePalette().Divider)
	return &splitDividerRenderer{
		div:     d,
		line:    line,
		objects: []fyne.CanvasObject{line},
	}
}

type splitDividerRenderer struct {
	div     *splitDivider
	line    *canvas.Rectangle
	objects []fyne.CanvasObject
}

func (r *splitDividerRenderer) MinSize() fyne.Size {
	return fyne.NewSize(9, 10)
}

func (r *splitDividerRenderer) Layout(size fyne.Size) {
	lineW := float32(1)
	if r.div.hovered || r.div.dragging {
		lineW = 2
	}
	r.line.Resize(fyne.NewSize(lineW, size.Height))
	r.line.Move(fyne.NewPos((size.Width-lineW)/2, 0))
}

func (r *splitDividerRenderer) Refresh() {
	p := ActivePalette()
	if r.div.dragging {
		r.line.FillColor = p.Accent
	} else if r.div.hovered {
		r.line.FillColor = mixNRGBA(p.Divider, p.Accent, 0.55)
	} else {
		r.line.FillColor = p.Divider
	}
	r.Layout(r.div.Size())
	r.line.Refresh()
}

func (r *splitDividerRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *splitDividerRenderer) Destroy()                     {}

// --- Custom Layouts ---

type splitPaneLayout struct {
	showLeft bool
	ratio    float32
	lastW    float32
}

func (l *splitPaneLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	if !l.showLeft {
		return fyne.NewSize(360, 480)
	}
	return fyne.NewSize(620, 480)
}

func (l *splitPaneLayout) ClampLeftWidth(totalW, leftW float32) float32 {
	const minLeft float32 = 250
	const minRight float32 = 290
	maxLeft := totalW - minRight - 1
	if maxLeft < minLeft {
		return totalW * 0.5
	}
	if leftW < minLeft {
		leftW = minLeft
	}
	if leftW > maxLeft {
		leftW = maxLeft
	}
	return leftW
}

func (l *splitPaneLayout) AdjustByDelta(dx float32) {
	if l.lastW <= 1 {
		return
	}
	curLeft := l.ClampLeftWidth(l.lastW, l.lastW*l.ratio)
	newLeft := l.ClampLeftWidth(l.lastW, curLeft+dx)
	l.ratio = newLeft / l.lastW
}

// Objects order: [0: leftPane, 1: rightPane, 2: splitDivider (overlayed on seam)]
func (l *splitPaneLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 3 {
		return
	}
	left, right, div := objects[0], objects[1], objects[2]
	l.lastW = size.Width

	if !l.showLeft {
		left.Hide()
		div.Hide()
		right.Show()
		right.Move(fyne.NewPos(0, 0))
		right.Resize(size)
		return
	}

	left.Show()
	right.Show()
	div.Show()

	if l.ratio <= 0 || l.ratio >= 1 {
		l.ratio = 0.565
	}
	leftW := l.ClampLeftWidth(size.Width, size.Width*l.ratio)

	const seamW float32 = 1
	const hitW float32 = 9

	left.Move(fyne.NewPos(0, 0))
	left.Resize(fyne.NewSize(leftW, size.Height))

	right.Move(fyne.NewPos(leftW+seamW, 0))
	right.Resize(fyne.NewSize(size.Width-leftW-seamW, size.Height))

	div.Move(fyne.NewPos(leftW-(hitW-seamW)/2, 0))
	div.Resize(fyne.NewSize(hitW, size.Height))
}

type toolbarLayout struct{}

func (l *toolbarLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(280, 46)
}

func (l *toolbarLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 3 {
		return
	}
	leftBtn, search, rightControls := objects[0], objects[1], objects[2]

	const padX float32 = 10
	const gap float32 = 10

	ls := leftBtn.MinSize()
	rs := rightControls.MinSize()

	leftBtn.Resize(ls)
	leftBtn.Move(fyne.NewPos(padX, (size.Height-ls.Height)/2))

	rightControls.Resize(rs)
	rightControls.Move(fyne.NewPos(size.Width-padX-rs.Width, (size.Height-rs.Height)/2))

	availLeft := padX + ls.Width + gap
	availRight := size.Width - padX - rs.Width - gap
	availW := availRight - availLeft
	if availW < 120 {
		availW = 120
	}
	searchW := availW * 0.82
	if searchW < 160 {
		searchW = availW
	}
	if searchW > 320 {
		searchW = 320
	}
	const searchH float32 = 32
	searchX := availLeft + (availW-searchW)/2
	search.Resize(fyne.NewSize(searchW, searchH))
	search.Move(fyne.NewPos(searchX, (size.Height-searchH)/2))
}

type footerLayout struct{}

func (l *footerLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(260, 46)
}

func (l *footerLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 2 {
		return
	}
	leftBtn, rightBtn := objects[0], objects[1]
	const padX float32 = 10

	ls := leftBtn.MinSize()
	leftBtn.Resize(ls)
	leftBtn.Move(fyne.NewPos(padX, (size.Height-ls.Height)/2))

	rs := rightBtn.MinSize()
	rightBtn.Resize(rs)
	rightBtn.Move(fyne.NewPos(size.Width-padX-rs.Width, (size.Height-rs.Height)/2))
}

// playerPaneLayout matches the exact vertical rhythm & proportions of docs/screenshot.png.
type playerPaneLayout struct {
	titleObj  *canvas.Text
	artistObj *canvas.Text
	fullTitle string
	fullArt   string
}

func (l *playerPaneLayout) MinSize(_ []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(340, 460)
}

func (l *playerPaneLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) < 14 {
		return
	}
	bg := objects[0]
	sidebarBtn := objects[1]
	settingsBtn := objects[2]
	expandBtn := objects[3]
	coverImg := objects[4]
	titleTxt := objects[5]
	artistTxt := objects[6]
	elapsedTxt := objects[7]
	seek := objects[8]
	durTxt := objects[9]
	prevBtn := objects[10]
	playBtn := objects[11]
	nextBtn := objects[12]
	toast := objects[13]

	bg.Move(fyne.NewPos(0, 0))
	bg.Resize(size)

	const topInset float32 = 12
	sbSize := sidebarBtn.MinSize()
	sidebarBtn.Resize(sbSize)
	sidebarBtn.Move(fyne.NewPos(topInset, topInset))

	exSize := expandBtn.MinSize()
	expandBtn.Resize(exSize)
	expandBtn.Move(fyne.NewPos(size.Width-topInset-exSize.Width, topInset))

	setSize := settingsBtn.MinSize()
	settingsBtn.Resize(setSize)
	settingsBtn.Move(fyne.NewPos(size.Width-topInset-exSize.Width-4-setSize.Width, topInset))

	topReserve := float32(44)
	bottomReserve := float32(26)
	usableH := size.Height - topReserve - bottomReserve

	const titleH float32 = 24
	const gapTitleArt float32 = 4
	const artistH float32 = 19
	const gapCoverText float32 = 16
	const gapTextSeek float32 = 34
	const seekH float32 = 22
	const gapSeekCtrl float32 = 34
	const ctrlH float32 = 52

	fixedBlocksH := gapCoverText + titleH + gapTitleArt + artistH + gapTextSeek + seekH + gapSeekCtrl + ctrlH
	maxCoverH := usableH - fixedBlocksH
	maxCoverW := size.Width - 56
	coverDim := maxCoverH
	if maxCoverW < coverDim {
		coverDim = maxCoverW
	}
	if coverDim > 380 {
		coverDim = 380
	}
	if coverDim < 160 {
		coverDim = 160
	}

	totalContentH := coverDim + fixedBlocksH
	startY := topReserve + (usableH-totalContentH)/2
	if startY < 38 {
		startY = 38
	}

	coverImg.Resize(fyne.NewSize(coverDim, coverDim))
	coverImg.Move(fyne.NewPos((size.Width-coverDim)/2, startY))

	textMaxW := size.Width - 40
	if textMaxW < 120 {
		textMaxW = 120
	}
	if l.titleObj != nil {
		newT := truncateText(l.fullTitle, l.titleObj.TextSize, l.titleObj.TextStyle, textMaxW)
		if l.titleObj.Text != newT {
			l.titleObj.Text = newT
			l.titleObj.Refresh()
		}
	}
	if l.artistObj != nil {
		newA := truncateText(l.fullArt, l.artistObj.TextSize, l.artistObj.TextStyle, textMaxW)
		if l.artistObj.Text != newA {
			l.artistObj.Text = newA
			l.artistObj.Refresh()
		}
	}

	y := startY + coverDim + gapCoverText
	titleTxt.Resize(fyne.NewSize(textMaxW, titleH))
	titleTxt.Move(fyne.NewPos((size.Width-textMaxW)/2, y))

	y += titleH + gapTitleArt
	artistTxt.Resize(fyne.NewSize(textMaxW, artistH))
	artistTxt.Move(fyne.NewPos((size.Width-textMaxW)/2, y))

	// Progress / Seek row spanning cleanly across the player pane
	y += artistH + gapTextSeek
	rowW := size.Width - 36
	if rowW > 460 {
		rowW = 460
	}
	if rowW < 200 {
		rowW = size.Width - 20
	}
	rowX := (size.Width - rowW) / 2

	const timeW float32 = 42
	const timeGap float32 = 10
	seekW := rowW - timeW*2 - timeGap*2
	if seekW < 60 {
		seekW = 60
	}

	timeTextH := fyne.MeasureText("00:00", 13, fyne.TextStyle{}).Height
	timeY := y + (seekH-timeTextH)/2

	elapsedTxt.Resize(fyne.NewSize(timeW, timeTextH))
	elapsedTxt.Move(fyne.NewPos(rowX, timeY))

	seek.Resize(fyne.NewSize(seekW, seekH))
	seek.Move(fyne.NewPos(rowX+timeW+timeGap, y))

	durTxt.Resize(fyne.NewSize(timeW, timeTextH))
	durTxt.Move(fyne.NewPos(rowX+timeW+timeGap+seekW+timeGap, timeY))

	// Transport controls spaced generously like docs/screenshot.png
	y += seekH + gapSeekCtrl
	prevSz := prevBtn.MinSize()
	playSz := playBtn.MinSize()
	nextSz := nextBtn.MinSize()
	ctrlGap := float32(46)
	if size.Width < 380 {
		ctrlGap = 30
	}
	ctrlTotalW := prevSz.Width + ctrlGap + playSz.Width + ctrlGap + nextSz.Width
	cx := (size.Width - ctrlTotalW) / 2

	prevBtn.Resize(prevSz)
	prevBtn.Move(fyne.NewPos(cx, y+(ctrlH-prevSz.Height)/2))

	playBtn.Resize(playSz)
	playBtn.Move(fyne.NewPos(cx+prevSz.Width+ctrlGap, y+(ctrlH-playSz.Height)/2))

	nextBtn.Resize(nextSz)
	nextBtn.Move(fyne.NewPos(cx+prevSz.Width+ctrlGap+playSz.Width+ctrlGap, y+(ctrlH-nextSz.Height)/2))

	toastSz := toast.MinSize()
	toast.Resize(toastSz)
	toast.Move(fyne.NewPos((size.Width-toastSz.Width)/2, size.Height-toastSz.Height-16))
}

// --- VolumeToast: unobtrusive pill shown briefly on volume / mode / theme changes ---

type volumeToast struct {
	widget.BaseWidget
	text string
}

func newVolumeToast() *volumeToast {
	t := &volumeToast{}
	t.ExtendBaseWidget(t)
	t.Hide()
	return t
}

func (t *volumeToast) SetText(text string) {
	t.text = text
	t.Refresh()
}

func (t *volumeToast) CreateRenderer() fyne.WidgetRenderer {
	p := ActivePalette()
	bg := canvas.NewRectangle(p.ToastBG)
	bg.CornerRadius = 12
	lbl := canvas.NewText(t.text, p.ToastFG)
	lbl.TextSize = 12
	lbl.Alignment = fyne.TextAlignCenter
	return &volumeToastRenderer{
		toast:   t,
		bg:      bg,
		lbl:     lbl,
		objects: []fyne.CanvasObject{bg, lbl},
	}
}

type volumeToastRenderer struct {
	toast   *volumeToast
	bg      *canvas.Rectangle
	lbl     *canvas.Text
	objects []fyne.CanvasObject
}

func (r *volumeToastRenderer) MinSize() fyne.Size {
	ts := fyne.MeasureText(r.toast.text, r.lbl.TextSize, r.lbl.TextStyle)
	w := ts.Width + 24
	if w < 90 {
		w = 90
	}
	return fyne.NewSize(w, 26)
}

func (r *volumeToastRenderer) Layout(size fyne.Size) {
	r.bg.Resize(size)
	r.bg.Move(fyne.NewPos(0, 0))
	ts := fyne.MeasureText(r.lbl.Text, r.lbl.TextSize, r.lbl.TextStyle)
	r.lbl.Resize(fyne.NewSize(size.Width, ts.Height))
	r.lbl.Move(fyne.NewPos(0, (size.Height-ts.Height)/2))
}

func (r *volumeToastRenderer) Refresh() {
	p := ActivePalette()
	r.bg.FillColor = p.ToastBG
	r.lbl.Color = p.ToastFG
	r.lbl.Text = r.toast.text
	r.Layout(r.toast.Size())
	r.bg.Refresh()
	r.lbl.Refresh()
}

func (r *volumeToastRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *volumeToastRenderer) Destroy()                     {}

// --- Helpers ---

func truncateText(text string, size float32, style fyne.TextStyle, maxWidth float32) string {
	if text == "" {
		return ""
	}
	if fyne.MeasureText(text, size, style).Width <= maxWidth {
		return text
	}
	runes := []rune(text)
	const ellipsis = "…"
	ellW := fyne.MeasureText(ellipsis, size, style).Width
	if ellW >= maxWidth {
		return ellipsis
	}

	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		w := fyne.MeasureText(string(runes[:mid]), size, style).Width + ellW
		if w <= maxWidth {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo <= 0 {
		return ellipsis
	}
	return string(runes[:lo]) + ellipsis
}

// --- WindowResizeGrip & OverlayLayout: 8-direction borderless window resize handles ---

type windowResizeGrip struct {
	widget.BaseWidget

	dir       resizeDir
	hovered   bool
	dragging  bool
	onDrag    func(dir resizeDir, ev *fyne.DragEvent)
	onDragEnd func()
}

func newWindowResizeGrip(dir resizeDir, onDrag func(resizeDir, *fyne.DragEvent), onDragEnd func()) *windowResizeGrip {
	g := &windowResizeGrip{
		dir:       dir,
		onDrag:    onDrag,
		onDragEnd: onDragEnd,
	}
	g.ExtendBaseWidget(g)
	return g
}

func (g *windowResizeGrip) Dragged(ev *fyne.DragEvent) {
	g.dragging = true
	if g.onDrag != nil {
		g.onDrag(g.dir, ev)
	}
	g.Refresh()
}

func (g *windowResizeGrip) DragEnd() {
	g.dragging = false
	g.Refresh()
	if g.onDragEnd != nil {
		g.onDragEnd()
	}
}

func (g *windowResizeGrip) MouseIn(_ *desktop.MouseEvent) {
	g.hovered = true
	g.Refresh()
	platformApplyResizeHoverCursor(g.dir)
}

func (g *windowResizeGrip) MouseMoved(_ *desktop.MouseEvent) {
	if g.hovered {
		platformApplyResizeHoverCursor(g.dir)
	}
}

func (g *windowResizeGrip) MouseOut() {
	g.hovered = false
	g.Refresh()
}

func (g *windowResizeGrip) Cursor() desktop.Cursor {
	if g.dir == resizeTop || g.dir == resizeBottom {
		return desktop.VResizeCursor
	}
	return desktop.HResizeCursor
}

func (g *windowResizeGrip) CreateRenderer() fyne.WidgetRenderer {
	barA := canvas.NewRectangle(color.Transparent)
	barB := canvas.NewRectangle(color.Transparent)
	barA.Hide()
	barB.Hide()
	return &windowResizeGripRenderer{
		grip:    g,
		barA:    barA,
		barB:    barB,
		objects: []fyne.CanvasObject{barA, barB},
	}
}

type windowResizeGripRenderer struct {
	grip    *windowResizeGrip
	barA    *canvas.Rectangle
	barB    *canvas.Rectangle
	objects []fyne.CanvasObject
}

func (r *windowResizeGripRenderer) MinSize() fyne.Size {
	return fyne.NewSize(0, 0)
}

func (r *windowResizeGripRenderer) Layout(size fyne.Size) {
	if !r.grip.hovered && !r.grip.dragging {
		r.barA.Hide()
		r.barB.Hide()
		return
	}

	const t float32 = 2
	dir := r.grip.dir

	switch dir {
	case resizeTop:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(0, 0))
		r.barA.Resize(fyne.NewSize(size.Width, t))
		r.barB.Hide()
	case resizeBottom:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(0, size.Height-t))
		r.barA.Resize(fyne.NewSize(size.Width, t))
		r.barB.Hide()
	case resizeLeft:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(0, 0))
		r.barA.Resize(fyne.NewSize(t, size.Height))
		r.barB.Hide()
	case resizeRight:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(size.Width-t, 0))
		r.barA.Resize(fyne.NewSize(t, size.Height))
		r.barB.Hide()
	case resizeTopLeft:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(0, 0))
		r.barA.Resize(fyne.NewSize(size.Width, t))
		r.barB.Show()
		r.barB.Move(fyne.NewPos(0, 0))
		r.barB.Resize(fyne.NewSize(t, size.Height))
	case resizeTopRight:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(0, 0))
		r.barA.Resize(fyne.NewSize(size.Width, t))
		r.barB.Show()
		r.barB.Move(fyne.NewPos(size.Width-t, 0))
		r.barB.Resize(fyne.NewSize(t, size.Height))
	case resizeBottomLeft:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(0, size.Height-t))
		r.barA.Resize(fyne.NewSize(size.Width, t))
		r.barB.Show()
		r.barB.Move(fyne.NewPos(0, 0))
		r.barB.Resize(fyne.NewSize(t, size.Height))
	case resizeBottomRight:
		r.barA.Show()
		r.barA.Move(fyne.NewPos(0, size.Height-t))
		r.barA.Resize(fyne.NewSize(size.Width, t))
		r.barB.Show()
		r.barB.Move(fyne.NewPos(size.Width-t, 0))
		r.barB.Resize(fyne.NewSize(t, size.Height))
	default:
		r.barA.Hide()
		r.barB.Hide()
	}
}

func (r *windowResizeGripRenderer) Refresh() {
	p := ActivePalette()
	var col color.Color = color.Transparent
	if r.grip.dragging {
		col = p.Accent
	} else if r.grip.hovered {
		col = mixNRGBA(p.Divider, p.Accent, 0.60)
	}
	r.barA.FillColor = col
	r.barB.FillColor = col
	r.Layout(r.grip.Size())
	r.barA.Refresh()
	r.barB.Refresh()
}

func (r *windowResizeGripRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *windowResizeGripRenderer) Destroy()                     {}

// Objects order: [0: contentRoot, 1: Top, 2: Bottom, 3: Left, 4: Right, 5: TopLeft, 6: TopRight, 7: BottomLeft, 8: BottomRight]
type windowResizeOverlayLayout struct {
	disabled bool
}

func (l *windowResizeOverlayLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	if len(objects) == 0 {
		return fyne.NewSize(360, 480)
	}
	return objects[0].MinSize()
}

func (l *windowResizeOverlayLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if len(objects) == 0 {
		return
	}
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(size)

	if len(objects) < 9 {
		return
	}
	if l.disabled {
		for i := 1; i < 9; i++ {
			objects[i].Hide()
		}
		return
	}

	for i := 1; i < 9; i++ {
		objects[i].Show()
	}

	const edgeT float32 = 5
	const cornerL float32 = 10

	horizW := size.Width - cornerL*2
	if horizW < 0 {
		horizW = 0
	}
	vertH := size.Height - cornerL*2
	if vertH < 0 {
		vertH = 0
	}

	// Top & Bottom edges
	objects[1].Move(fyne.NewPos(cornerL, 0))
	objects[1].Resize(fyne.NewSize(horizW, edgeT))

	objects[2].Move(fyne.NewPos(cornerL, size.Height-edgeT))
	objects[2].Resize(fyne.NewSize(horizW, edgeT))

	// Left & Right edges
	objects[3].Move(fyne.NewPos(0, cornerL))
	objects[3].Resize(fyne.NewSize(edgeT, vertH))

	objects[4].Move(fyne.NewPos(size.Width-edgeT, cornerL))
	objects[4].Resize(fyne.NewSize(edgeT, vertH))

	// 4 Corners
	objects[5].Move(fyne.NewPos(0, 0))
	objects[5].Resize(fyne.NewSize(cornerL, cornerL))

	objects[6].Move(fyne.NewPos(size.Width-cornerL, 0))
	objects[6].Resize(fyne.NewSize(cornerL, cornerL))

	objects[7].Move(fyne.NewPos(0, size.Height-cornerL))
	objects[7].Resize(fyne.NewSize(cornerL, cornerL))

	objects[8].Move(fyne.NewPos(size.Width-cornerL, size.Height-cornerL))
	objects[8].Resize(fyne.NewSize(cornerL, cornerL))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
