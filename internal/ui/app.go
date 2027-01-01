package ui

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"melos/internal/audio"
	"melos/internal/playlist"
	"melos/internal/youtube"
)

const (
	prefKeyLanguage           = "language"
	prefKeyTheme              = "theme_mode"
	prefKeyDynamicColors      = "dynamic_cover_colors"
	prefKeyWindowBlur         = "window_blur_enabled"
	prefKeyWindowTransparency = "window_transparency_pct"
	prefKeySplitRatio         = "split_ratio"
	prefKeyVolume             = "volume"
	prefKeyLastDir            = "last_dir"
	prefKeyRepeat             = "repeat_mode"
	prefKeyShuffle            = "shuffle"
	prefKeyWindowWidth        = "window_width"
	prefKeyWindowHeight       = "window_height"

	defaultSplitRatio         = 0.565
	defaultWindowTransparency = 20.0
	defaultWindowWidth        = 920
	defaultWindowHeight       = 636
	minWindowWidth            = 360
	minWindowHeight           = 480
)

// App coordinates the borderless Melos window, audio engine, playlist queue,
// draggable split layout, window blur/translucency, localization, and adaptive cover-color theming.
type App struct {
	fyneApp    fyne.App
	win        fyne.Window
	melosTheme *MelosTheme
	lang       Language

	engine *audio.Engine
	queue  *playlist.Queue
	yt     *youtube.Service

	// Window blur, translucency, borderless drag & 8-way resize state
	windowBlurEnabled  bool
	windowTransparency float64 // percentage [0..50]
	winEffects         windowEffectsManager
	winDrag            windowDragController
	winResize          windowResizeController
	settingsModal      *widget.PopUp
	ytModal            *widget.PopUp
	ytModalCancel      func()

	// Async remote stream loading state
	playGen      atomic.Uint64
	loadingTrack atomic.Bool
	loadCancelMu sync.Mutex
	loadCancel   context.CancelFunc

	// Filtered view of queue indices
	filteredIdx []int
	searchQuery string

	// Animation & lifecycle
	eqTime      float64
	eqLevels    [3]float64
	eqActive    atomic.Bool
	mountedRows []*trackRow
	done        chan struct{}
	closeOnce   sync.Once
	metaJobs    chan *playlist.Track
	settingsCh  chan fyne.Settings

	// Toast timer
	toastGen uint64

	// Split & player layouts
	splitLayout  *splitPaneLayout
	splitRoot    *fyne.Container
	splitDivider *splitDivider
	playerLayout *playerPaneLayout
	playerPane   *fyne.Container

	// Outer chromeless window hairline borders & 8-way resize grips (hidden in fullscreen)
	frameBorders [4]*canvas.Rectangle
	resizeLayout *windowResizeOverlayLayout
	resizeGrips  [8]*windowResizeGrip
	windowRoot   *fyne.Container

	// Surfaces & dividers updated on live theme/cover-color/blur changes
	toolbarBackdrop *toolbarBackdrop
	toolbarDivider  *canvas.Rectangle
	listBG          *canvas.Rectangle
	footerBG        *canvas.Rectangle
	footerDivider   *canvas.Rectangle
	playerBackdrop  *playerBackdrop

	// Left pane widgets
	closeWindowBtn *iconButton
	searchBox      *searchBox
	repeatBtn      *iconButton
	shuffleBtn     *iconButton
	trackList      *widget.List
	emptyStateLbl  *canvas.Text
	emptyStateWrap *fyne.Container
	openFilesBtn   *footerButton
	clearQueueBtn  *footerButton
	footerInner    *fyne.Container

	// Right pane widgets
	showSidebarBtn *iconButton
	settingsBtn    *iconButton
	expandBtn      *iconButton
	coverImg       *canvas.Image
	titleTxt       *canvas.Text
	artistTxt      *canvas.Text
	elapsedTxt     *canvas.Text
	durationTxt    *canvas.Text
	seekBar        *seekBar
	prevBtn        *iconButton
	playPauseBtn   *iconButton
	nextBtn        *iconButton
	toast          *volumeToast
}

// NewApp creates and configures the chromeless Melos desktop application.
func NewApp(a fyne.App, initialPaths []string) *App {
	prefs := a.Preferences()
	savedTheme := ThemeMode(prefs.StringWithFallback(prefKeyTheme, string(ThemeAuto)))
	dynColors := prefs.BoolWithFallback(prefKeyDynamicColors, true)

	mt := NewMelosTheme(savedTheme, dynColors, color.NRGBA{}, false)
	a.Settings().SetTheme(mt)
	a.SetIcon(iconApp)

	// Create borderless (no OS titlebar) window via Fyne's desktop driver.
	var w fyne.Window
	if drv, ok := a.Driver().(desktop.Driver); ok {
		w = drv.CreateSplashWindow()
		w.SetTitle("Melos")
		w.SetFixedSize(false)
	} else {
		w = a.NewWindow("Melos")
	}
	w.SetIcon(iconApp)
	w.SetPadded(false)
	w.Resize(windowSizeFromPreferences(prefs))
	w.CenterOnScreen()

	m := &App{
		fyneApp:    a,
		win:        w,
		melosTheme: mt,
		engine:     audio.NewEngine(),
		queue:      playlist.NewQueue(),
		yt:         youtube.NewService(),
		eqLevels:   [3]float64{0.24, 0.12, 0.19},
		done:       make(chan struct{}),
		metaJobs:   make(chan *playlist.Track, 512),
		settingsCh: make(chan fyne.Settings, 4),
	}

	m.restorePreferences()
	m.buildUI()
	m.applyThemeVisuals()
	m.wireEvents()
	m.startBackgroundWorkers()

	if len(initialPaths) > 0 {
		m.addInputs(initialPaths)
	}

	return m
}

// ShowAndRun displays the main window and starts the Fyne event loop.
func (m *App) ShowAndRun() {
	m.win.ShowAndRun()
}

// windowSizeFromPreferences returns the last window size chosen by the user,
// falling back to the default startup size on first launch.
func windowSizeFromPreferences(prefs fyne.Preferences) fyne.Size {
	width := float32(prefs.FloatWithFallback(prefKeyWindowWidth, defaultWindowWidth))
	height := float32(prefs.FloatWithFallback(prefKeyWindowHeight, defaultWindowHeight))
	if width < minWindowWidth {
		width = minWindowWidth
	}
	if height < minWindowHeight {
		height = minWindowHeight
	}
	return fyne.NewSize(width, height)
}

func (m *App) restorePreferences() {
	prefs := m.fyneApp.Preferences()
	m.lang = NormalizeLanguage(prefs.String(prefKeyLanguage))

	vol := prefs.FloatWithFallback(prefKeyVolume, 1.0)
	m.engine.SetVolume(vol)

	rep := prefs.IntWithFallback(prefKeyRepeat, int(playlist.RepeatOff))
	for int(m.queue.Repeat()) != rep && rep >= 0 && rep <= 2 {
		m.queue.CycleRepeat()
	}

	if prefs.BoolWithFallback(prefKeyShuffle, false) {
		m.queue.ToggleShuffle()
	}

	m.windowBlurEnabled = prefs.BoolWithFallback(prefKeyWindowBlur, false)
	transp := prefs.FloatWithFallback(prefKeyWindowTransparency, defaultWindowTransparency)
	if transp < 0 {
		transp = 0
	} else if transp > 50 {
		transp = 50
	}
	m.windowTransparency = transp
}

func (m *App) buildUI() {
	p := ActivePalette()
	tr := m.tr()

	// --- Left Pane: Toolbar ---
	// Top-left X closes the chromeless player window cleanly.
	m.closeWindowBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Close },
		fyne.NewSize(30, 30), fyne.NewSize(16, 16),
		func() { m.win.Close() },
	)

	m.searchBox = newSearchBox(tr.SearchPlaceholder, func(q string) {
		m.searchQuery = q
		m.refreshFilteredList()
	})

	m.repeatBtn = newIconButton(
		m.repeatIconGetter(m.queue.Repeat()),
		fyne.NewSize(30, 30), fyne.NewSize(19, 19),
		func() { m.cycleRepeat() },
	)

	m.shuffleBtn = newIconButton(
		m.shuffleIconGetter(m.queue.Shuffle()),
		fyne.NewSize(30, 30), fyne.NewSize(19, 19),
		func() { m.toggleShuffle() },
	)

	rightToolbarBtns := container.NewHBox(m.repeatBtn, m.shuffleBtn)
	m.toolbarBackdrop = newToolbarBackdrop(
		func(ev *fyne.DragEvent) { m.handleWindowDrag(ev) },
		func() { m.handleWindowDragEnd() },
	)
	toolbarInner := container.New(&toolbarLayout{}, m.closeWindowBtn, m.searchBox, rightToolbarBtns)
	m.toolbarDivider = canvas.NewRectangle(p.Divider)
	m.toolbarDivider.SetMinSize(fyne.NewSize(0, 1))
	toolbar := container.NewBorder(nil, m.toolbarDivider, nil, nil, container.NewStack(m.toolbarBackdrop, toolbarInner))

	// --- Left Pane: Track List ---
	m.trackList = widget.NewList(
		func() int {
			return len(m.filteredIdx)
		},
		func() fyne.CanvasObject {
			row := newTrackRow(
				func(queueIdx int) {
					m.handleTrackRowClicked(queueIdx)
				},
				func(queueIdx int, pos fyne.Position) {
					m.showTrackContextMenu(queueIdx, pos)
				},
			)
			m.mountedRows = append(m.mountedRows, row)
			return row
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(m.filteredIdx) {
				return
			}
			qIdx := m.filteredIdx[id]
			track := m.queue.TrackAt(qIdx)
			if track == nil {
				return
			}
			_, curIdx := m.queue.Current()
			isActive := qIdx == curIdx

			row := obj.(*trackRow)
			row.Update(qIdx, track.Title, m.displayArtist(track.Artist), track.ThumbImage, isActive, m.currentEqLevels32())
		},
	)
	m.trackList.HideSeparators = true
	m.trackList.OnSelected = func(id widget.ListItemID) {
		m.trackList.UnselectAll()
		if id < 0 || id >= len(m.filteredIdx) {
			return
		}
		m.handleTrackRowClicked(m.filteredIdx[id])
	}

	themedList := container.NewThemeOverride(m.trackList, &transparentListTheme{})
	m.listBG = canvas.NewRectangle(p.ListBG)
	m.emptyStateLbl = canvas.NewText(tr.EmptyQueueHint, p.TextMuted)
	m.emptyStateLbl.TextSize = 13.5
	m.emptyStateLbl.Alignment = fyne.TextAlignCenter
	m.emptyStateWrap = container.NewCenter(m.emptyStateLbl)

	listStack := container.NewStack(m.listBG, themedList, m.emptyStateWrap)

	// --- Left Pane: Footer ---
	m.openFilesBtn = newFooterButton(
		tr.OpenFiles,
		func(ic *IconSet) fyne.Resource { return ic.Folder },
		func() { m.showOpenFilesMenu() },
	)
	m.clearQueueBtn = newFooterButton(
		tr.ClearQueue,
		func(ic *IconSet) fyne.Resource { return ic.Broom },
		func() { m.clearQueue() },
	)

	m.footerBG = canvas.NewRectangle(p.ToolbarBG)
	m.footerInner = container.New(&footerLayout{}, m.openFilesBtn, m.clearQueueBtn)
	m.footerDivider = canvas.NewRectangle(p.Divider)
	m.footerDivider.SetMinSize(fyne.NewSize(0, 1))
	footer := container.NewBorder(m.footerDivider, nil, nil, nil, container.NewStack(m.footerBG, m.footerInner))

	leftPane := container.NewBorder(toolbar, footer, nil, nil, listStack)

	// --- Right Pane: Now Playing ---
	m.playerBackdrop = newPlayerBackdrop(
		func(deltaY float32) {
			if deltaY > 0 {
				m.adjustVolume(0.05)
			} else if deltaY < 0 {
				m.adjustVolume(-0.05)
			}
		},
		func(absPos fyne.Position) {
			m.showPlayerContextMenu(absPos)
		},
		func(ev *fyne.DragEvent) {
			m.handleWindowDrag(ev)
		},
		func() {
			m.handleWindowDragEnd()
		},
	)

	// Only shown if user hides the playlist via context menu or shortcut L.
	m.showSidebarBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Sidebar },
		fyne.NewSize(34, 34), fyne.NewSize(19, 19),
		func() { m.setSidebarVisible(true) },
	)
	m.showSidebarBtn.Hide()

	// Top-right settings gear opens Melos Settings dialog.
	m.settingsBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Settings },
		fyne.NewSize(34, 34), fyne.NewSize(19, 19),
		func() { m.showSettingsDialog() },
	)

	// Top-right expand button toggles window fullscreen.
	m.expandBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Expand },
		fyne.NewSize(34, 34), fyne.NewSize(18, 18),
		func() { m.toggleFullscreen() },
	)

	_, defaultCover := DefaultArtwork()
	m.coverImg = canvas.NewImageFromImage(defaultCover)
	m.coverImg.FillMode = canvas.ImageFillContain
	m.coverImg.ScaleMode = canvas.ImageScaleSmooth

	m.titleTxt = canvas.NewText("Melos", p.TextPrimary)
	m.titleTxt.TextSize = 18.5
	m.titleTxt.Alignment = fyne.TextAlignCenter

	m.artistTxt = canvas.NewText(tr.IdleSubtitle, p.TextSecondary)
	m.artistTxt.TextSize = 13.5
	m.artistTxt.Alignment = fyne.TextAlignCenter

	m.elapsedTxt = canvas.NewText("00:00", p.TextPrimary)
	m.elapsedTxt.TextSize = 13
	m.elapsedTxt.Alignment = fyne.TextAlignTrailing

	m.durationTxt = canvas.NewText("00:00", p.TextPrimary)
	m.durationTxt.TextSize = 13
	m.durationTxt.Alignment = fyne.TextAlignLeading

	m.seekBar = newSeekBar(
		func(f float64) {
			dur := m.engine.Duration()
			if dur > 0 {
				preview := time.Duration(f * float64(dur))
				m.elapsedTxt.Text = formatDuration(preview)
				m.elapsedTxt.Refresh()
			}
		},
		func(f float64) {
			if err := m.engine.SeekFraction(f); err == nil {
				m.updatePlaybackClock()
			}
		},
	)

	m.prevBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Prev },
		fyne.NewSize(46, 46), fyne.NewSize(28, 28),
		func() { m.previousTrack() },
	)
	m.prevBtn.cornerRadius = 23

	m.playPauseBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Play },
		fyne.NewSize(54, 54), fyne.NewSize(32, 32),
		func() { m.togglePlayPause() },
	)
	m.playPauseBtn.cornerRadius = 27

	m.nextBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Next },
		fyne.NewSize(46, 46), fyne.NewSize(28, 28),
		func() { m.nextTrack(false) },
	)
	m.nextBtn.cornerRadius = 23

	m.toast = newVolumeToast()

	m.playerLayout = &playerPaneLayout{
		titleObj:  m.titleTxt,
		artistObj: m.artistTxt,
		fullTitle: "Melos",
		fullArt:   tr.IdleSubtitle,
	}

	m.playerPane = container.New(m.playerLayout,
		m.playerBackdrop,
		m.showSidebarBtn,
		m.settingsBtn,
		m.expandBtn,
		m.coverImg,
		m.titleTxt,
		m.artistTxt,
		m.elapsedTxt,
		m.seekBar,
		m.durationTxt,
		m.prevBtn,
		m.playPauseBtn,
		m.nextBtn,
		m.toast,
	)

	// --- Adjustable Draggable Split Container ---
	savedRatio := float32(m.fyneApp.Preferences().FloatWithFallback(prefKeySplitRatio, defaultSplitRatio))
	if savedRatio < 0.25 || savedRatio > 0.78 {
		savedRatio = defaultSplitRatio
	}
	m.splitLayout = &splitPaneLayout{
		showLeft: true,
		ratio:    savedRatio,
	}

	m.splitDivider = newSplitDivider(
		func(dx float32) {
			m.splitLayout.AdjustByDelta(dx)
			m.splitRoot.Refresh()
		},
		func() {
			m.fyneApp.Preferences().SetFloat(prefKeySplitRatio, float64(m.splitLayout.ratio))
		},
		func() {
			m.splitLayout.ratio = defaultSplitRatio
			m.fyneApp.Preferences().SetFloat(prefKeySplitRatio, defaultSplitRatio)
			m.splitRoot.Refresh()
		},
	)

	m.splitRoot = container.New(m.splitLayout, leftPane, m.playerPane, m.splitDivider)

	// Crisp 1px outer frame around the borderless window (hidden in fullscreen)
	for i := range m.frameBorders {
		b := canvas.NewRectangle(p.Divider)
		if i < 2 {
			b.SetMinSize(fyne.NewSize(0, 1))
		} else {
			b.SetMinSize(fyne.NewSize(1, 0))
		}
		m.frameBorders[i] = b
	}
	framedRoot := container.NewBorder(
		m.frameBorders[0],
		m.frameBorders[1],
		m.frameBorders[2],
		m.frameBorders[3],
		m.splitRoot,
	)

	// 8-direction outer resize handles for the borderless window (no OS titlebar required)
	resizeDirs := [8]resizeDir{
		resizeTop,
		resizeBottom,
		resizeLeft,
		resizeRight,
		resizeTopLeft,
		resizeTopRight,
		resizeBottomLeft,
		resizeBottomRight,
	}
	overlayObjs := make([]fyne.CanvasObject, 0, 9)
	overlayObjs = append(overlayObjs, framedRoot)
	for i, dir := range resizeDirs {
		g := newWindowResizeGrip(
			dir,
			func(d resizeDir, ev *fyne.DragEvent) { m.handleWindowResize(d, ev) },
			func() { m.handleWindowResizeEnd() },
		)
		m.resizeGrips[i] = g
		overlayObjs = append(overlayObjs, g)
	}
	m.resizeLayout = &windowResizeOverlayLayout{}
	m.windowRoot = container.New(m.resizeLayout, overlayObjs...)

	m.win.SetContent(m.windowRoot)
	m.updateEmptyState()
}

func (m *App) wireEvents() {
	m.engine.SetOnTrackEnded(func() {
		fyne.Do(func() {
			m.nextTrack(true)
		})
	})

	// Listen for OS or manual theme changes
	m.fyneApp.Settings().AddChangeListener(m.settingsCh)
	go func() {
		for {
			select {
			case <-m.done:
				return
			case <-m.settingsCh:
				fyne.Do(func() {
					m.applyThemeVisuals()
				})
			}
		}
	}()

	// Drag-and-drop files or folders directly onto the window
	m.win.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		paths := make([]string, 0, len(uris))
		for _, u := range uris {
			if u != nil && u.Path() != "" {
				paths = append(paths, filepath.FromSlash(u.Path()))
			}
		}
		if len(paths) > 0 {
			m.addInputs(paths)
		}
	})

	// Global keyboard shortcuts when not typing in search box or modal dialogs
	m.win.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
		if m.ytModal != nil {
			if ev.Name == fyne.KeyEscape {
				m.closeYouTubeDialog()
			}
			return
		}
		if m.settingsModal != nil {
			if ev.Name == fyne.KeyEscape {
				m.settingsModal.Hide()
				m.settingsModal = nil
			}
			return
		}
		if m.win.Canvas().Focused() == m.searchBox.Entry() {
			if ev.Name == fyne.KeyEscape {
				m.searchBox.SetText("")
				m.win.Canvas().Unfocus()
			}
			return
		}

		switch ev.Name {
		case fyne.KeySpace:
			m.togglePlayPause()
		case fyne.KeyLeft:
			if m.engine.HasTrack() {
				_ = m.engine.SeekBy(-5 * time.Second)
				m.updatePlaybackClock()
			}
		case fyne.KeyRight:
			if m.engine.HasTrack() {
				_ = m.engine.SeekBy(5 * time.Second)
				m.updatePlaybackClock()
			}
		case fyne.KeyP:
			m.previousTrack()
		case fyne.KeyN:
			m.nextTrack(false)
		case fyne.KeyUp:
			m.adjustVolume(0.05)
		case fyne.KeyDown:
			m.adjustVolume(-0.05)
		case fyne.KeyM:
			muted := m.engine.ToggleMute()
			if muted {
				m.showToast(m.tr().ToastMuted)
			} else {
				vol, _ := m.engine.Volume()
				m.showToast(fmt.Sprintf(m.tr().ToastVolumeFmt, int(math.Round(vol*100))))
			}
		case fyne.KeyR:
			m.cycleRepeat()
		case fyne.KeyS:
			m.toggleShuffle()
		case fyne.KeyT:
			m.cycleThemeMode()
		case fyne.KeyC:
			m.toggleDynamicColors()
		case fyne.KeyB:
			m.toggleWindowBlur()
		case fyne.KeyL:
			m.setSidebarVisible(!m.splitLayout.showLeft)
		case fyne.KeyComma:
			m.showSettingsDialog()
		case fyne.KeyF, fyne.KeyF11:
			m.toggleFullscreen()
		case fyne.KeyEscape:
			if m.win.FullScreen() {
				m.toggleFullscreen()
			}
		}
	})

	m.win.SetOnClosed(func() {
		m.closeOnce.Do(func() {
			m.saveWindowSize()
			m.cancelPendingLoad()
			close(m.done)
			m.engine.Close()
			m.yt.Close()
		})
	})
}

func (m *App) startBackgroundWorkers() {
	// 60 FPS lock-free equalizer & throttled playback clock loop with frame backpressure
	go func() {
		ticker := time.NewTicker(16 * time.Millisecond)
		defer ticker.Stop()

		var uiPending atomic.Bool
		lastTick := time.Now()
		clockDiv := 0

		for {
			select {
			case <-m.done:
				return
			case now := <-ticker.C:
				dt := now.Sub(lastTick).Seconds()
				lastTick = now
				if dt < 0.004 {
					dt = 0.004
				} else if dt > 0.05 {
					dt = 0.05
				}

				playing := m.engine.IsPlaying()
				if playing {
					m.eqActive.Store(true)
				} else if !m.eqActive.Load() {
					continue // completely idle when paused & bars have settled
				}

				clockDiv++
				updateClock := playing && (clockDiv%5 == 0)

				// Never queue more than one UI frame at a time to guarantee zero input lag
				if !uiPending.CompareAndSwap(false, true) {
					continue
				}
				fyne.Do(func() {
					defer uiPending.Store(false)
					m.stepEqualizerFrame(dt, playing)
					if updateClock {
						m.updatePlaybackClock()
					}
				})
			}
		}
	}()

	// Background metadata & artwork enrichment worker
	go func() {
		for {
			select {
			case <-m.done:
				return
			case track := <-m.metaJobs:
				if track == nil {
					continue
				}
				m.enrichTrack(track)
			}
		}
	}()

	// Apply saved OS window blur & transparency as soon as Fyne creates the underlying GLFW window
	go func() {
		ticker := time.NewTicker(40 * time.Millisecond)
		defer ticker.Stop()
		for attempt := 0; attempt < 50; attempt++ {
			select {
			case <-m.done:
				return
			case <-ticker.C:
				var ready atomic.Bool
				doneCh := make(chan struct{})
				fyne.Do(func() {
					ready.Store(m.syncWindowEffects(true))
					close(doneCh)
				})
				select {
				case <-doneCh:
				case <-m.done:
					return
				}
				if ready.Load() {
					return
				}
			}
		}
	}()
}

func (m *App) enrichTrack(track *playlist.Track) {
	if track == nil {
		return
	}

	if track.IsRemote() {
		if track.MetaLoaded {
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			select {
			case <-m.done:
				cancel()
			case <-ctx.Done():
			}
		}()
		img, coverHash, err := m.yt.FetchThumbnail(ctx, track.VideoID, track.ThumbURL)
		cancel()

		var thumb, cover = DefaultArtwork()
		var accent color.NRGBA
		var hasAccent bool
		if err == nil && img != nil {
			thumb, cover, accent, hasAccent = PrepareArtworkCached(coverHash, img)
		}

		updated := m.queue.UpdateTrackMetadata(
			track.ID,
			"",
			"",
			track.Album,
			track.Duration,
			thumb,
			cover,
			accent,
			hasAccent,
		)
		if !updated {
			return
		}
		trackID := track.ID
		fyne.Do(func() {
			m.trackList.Refresh()
			if cur, _ := m.queue.Current(); cur != nil && cur.ID == trackID {
				m.applyNowPlayingTrack(cur)
			}
		})
		return
	}

	meta := audio.ReadMetadata(track.Path)
	thumb, cover, accent, hasAccent := PrepareArtworkCached(meta.CoverHash, meta.Cover)
	updated := m.queue.UpdateTrackMetadata(
		track.ID,
		meta.Title,
		meta.Artist,
		meta.Album,
		meta.Duration,
		thumb,
		cover,
		accent,
		hasAccent,
	)
	if !updated {
		return
	}
	trackID := track.ID
	fyne.Do(func() {
		if m.searchQuery != "" {
			m.refreshFilteredList()
		} else {
			m.trackList.Refresh()
		}
		if cur, _ := m.queue.Current(); cur != nil && cur.ID == trackID {
			m.applyNowPlayingTrack(cur)
		}
	})
}

// --- Theme & Adaptive Cover Color Management ---

func (m *App) rebuildTheme(mode ThemeMode, dynEnabled bool, coverAccent color.NRGBA, hasCoverAccent bool) {
	perPixel, surfAlpha := m.melosTheme.SurfaceAlpha()
	mt := NewMelosTheme(mode, dynEnabled, coverAccent, hasCoverAccent)
	mt.SetSurfaceAlpha(perPixel, surfAlpha)
	m.melosTheme = mt
	m.fyneApp.Settings().SetTheme(mt)
	m.applyThemeVisuals()
}

func (m *App) tr() Translations {
	return TranslationsFor(m.lang)
}

func (m *App) displayArtist(artist string) string {
	if artist == "" || artist == "Unknown Artist" {
		return m.tr().UnknownArtist
	}
	return artist
}

func (m *App) setLanguage(lang Language) {
	lang = NormalizeLanguage(string(lang))
	if m.lang == lang {
		return
	}
	m.lang = lang
	m.fyneApp.Preferences().SetString(prefKeyLanguage, string(lang))
	m.applyLanguageVisuals()
}

func (m *App) applyLanguageVisuals() {
	tr := m.tr()
	m.searchBox.SetPlaceHolder(tr.SearchPlaceholder)
	m.openFilesBtn.SetLabel(tr.OpenFiles)
	m.clearQueueBtn.SetLabel(tr.ClearQueue)
	if m.footerInner != nil {
		m.footerInner.Refresh()
	}

	m.updateEmptyState()

	if cur, _ := m.queue.Current(); cur != nil {
		m.playerLayout.fullArt = m.displayArtist(cur.Artist)
	} else {
		m.playerLayout.fullArt = tr.IdleSubtitle
	}
	m.playerPane.Refresh()
	m.trackList.Refresh()
}

func (m *App) setThemeMode(mode ThemeMode, notify bool) {
	acc, hasAcc := m.melosTheme.CoverAccent()
	dyn := m.melosTheme.DynamicColorsEnabled()
	m.fyneApp.Preferences().SetString(prefKeyTheme, string(mode))
	m.rebuildTheme(mode, dyn, acc, hasAcc)

	if notify {
		tr := m.tr()
		switch mode {
		case ThemeLight:
			m.showToast(tr.ToastThemeLight)
		case ThemeDark:
			m.showToast(tr.ToastThemeDark)
		default:
			m.showToast(tr.ToastThemeSystem)
		}
	}
}

func (m *App) cycleThemeMode() {
	switch m.melosTheme.Mode() {
	case ThemeAuto:
		m.setThemeMode(ThemeLight, true)
	case ThemeLight:
		m.setThemeMode(ThemeDark, true)
	default:
		m.setThemeMode(ThemeAuto, true)
	}
}

func (m *App) toggleDynamicColors() {
	next := !m.melosTheme.DynamicColorsEnabled()
	m.fyneApp.Preferences().SetBool(prefKeyDynamicColors, next)
	acc, hasAcc := m.melosTheme.CoverAccent()
	m.rebuildTheme(m.melosTheme.Mode(), next, acc, hasAcc)
	if next {
		m.showToast(m.tr().ToastCoverColorsOn)
	} else {
		m.showToast(m.tr().ToastCoverColorsOff)
	}
}

func (m *App) setCoverAccent(accent color.NRGBA, hasAccent bool) {
	curAcc, curHas := m.melosTheme.CoverAccent()
	if curHas == hasAccent && (!hasAccent || curAcc == accent) {
		return
	}
	m.rebuildTheme(m.melosTheme.Mode(), m.melosTheme.DynamicColorsEnabled(), accent, hasAccent)
}

func (m *App) refreshSurfaceVisuals() {
	p := ActivePalette()

	for _, b := range m.frameBorders {
		b.FillColor = p.Divider
		b.Refresh()
	}
	for _, g := range m.resizeGrips {
		if g != nil {
			g.Refresh()
		}
	}

	m.toolbarBackdrop.Refresh()
	m.toolbarDivider.FillColor = p.Divider
	m.toolbarDivider.Refresh()
	m.listBG.FillColor = p.ListBG
	m.listBG.Refresh()
	m.footerBG.FillColor = p.ToolbarBG
	m.footerBG.Refresh()
	m.footerDivider.FillColor = p.Divider
	m.footerDivider.Refresh()

	m.splitDivider.Refresh()
	m.playerBackdrop.Refresh()
	m.searchBox.Refresh()
	m.seekBar.Refresh()
	m.trackList.Refresh()

	if c := m.win.Canvas(); c != nil && c.Content() != nil {
		c.Refresh(c.Content())
	}
}

func (m *App) applyThemeVisuals() {
	p := ActivePalette()

	m.emptyStateLbl.Color = p.TextMuted
	m.emptyStateLbl.Refresh()

	m.titleTxt.Color = p.TextPrimary
	m.titleTxt.Refresh()
	m.artistTxt.Color = p.TextSecondary
	m.artistTxt.Refresh()
	m.elapsedTxt.Color = p.TextPrimary
	m.elapsedTxt.Refresh()
	m.durationTxt.Color = p.TextPrimary
	m.durationTxt.Refresh()

	m.closeWindowBtn.Refresh()
	m.repeatBtn.Refresh()
	m.shuffleBtn.Refresh()
	m.openFilesBtn.Refresh()
	m.clearQueueBtn.Refresh()
	m.showSidebarBtn.Refresh()
	m.settingsBtn.Refresh()
	m.expandBtn.Refresh()
	m.prevBtn.Refresh()
	m.playPauseBtn.Refresh()
	m.nextBtn.Refresh()
	m.toast.Refresh()

	m.refreshSurfaceVisuals()
	m.syncWindowEffects(false)
}

func (m *App) syncWindowEffects(force bool) bool {
	ready, perPixel, surfAlpha := m.winEffects.Apply(
		m.win,
		m.windowBlurEnabled,
		m.windowTransparency,
		ActivePalette().IsDark,
		force,
	)
	if ready && m.melosTheme.SetSurfaceAlpha(perPixel, surfAlpha) {
		m.refreshSurfaceVisuals()
	}
	return ready
}

func (m *App) setWindowBlurEnabled(enabled bool, notify bool) {
	m.windowBlurEnabled = enabled
	m.fyneApp.Preferences().SetBool(prefKeyWindowBlur, enabled)
	if enabled && m.windowTransparency < 5 {
		m.windowTransparency = defaultWindowTransparency
		m.fyneApp.Preferences().SetFloat(prefKeyWindowTransparency, m.windowTransparency)
	}
	m.syncWindowEffects(true)

	if notify {
		tr := m.tr()
		if enabled {
			m.showToast(fmt.Sprintf(tr.ToastWindowBlurOnFmt, int(math.Round(m.windowTransparency))))
		} else {
			m.showToast(tr.ToastWindowBlurOff)
		}
	}
}

func (m *App) setWindowTransparency(pct float64) {
	if pct < 0 {
		pct = 0
	} else if pct > 50 {
		pct = 50
	}
	m.windowTransparency = pct
	m.fyneApp.Preferences().SetFloat(prefKeyWindowTransparency, pct)
	m.syncWindowEffects(false)
}

func (m *App) toggleWindowBlur() {
	m.setWindowBlurEnabled(!m.windowBlurEnabled, true)
}

func (m *App) handleWindowDrag(ev *fyne.DragEvent) {
	m.winDrag.Dragged(m.win, ev, m.windowBlurEnabled, ActivePalette().IsDark)
}

func (m *App) handleWindowDragEnd() {
	m.winDrag.DragEnd(m.windowBlurEnabled, ActivePalette().IsDark)
}

func (m *App) handleWindowResize(dir resizeDir, ev *fyne.DragEvent) {
	minSz := m.splitLayout.MinSize(nil)
	if m.windowRoot != nil {
		minSz = m.windowRoot.MinSize()
	}
	m.winResize.Dragged(m.win, dir, ev, minSz, m.windowBlurEnabled, ActivePalette().IsDark)
}

func (m *App) handleWindowResizeEnd() {
	m.winResize.DragEnd(m.windowBlurEnabled, ActivePalette().IsDark)
	m.saveWindowSize()
}

// saveWindowSize persists the current window dimensions so the next launch
// restores the size the user adjusted. Fullscreen sizes are never saved.
func (m *App) saveWindowSize() {
	if m.win == nil || m.win.FullScreen() {
		return
	}
	size := m.win.Canvas().Size()
	if size.Width < 1 || size.Height < 1 {
		return
	}
	prefs := m.fyneApp.Preferences()
	prefs.SetFloat(prefKeyWindowWidth, float64(size.Width))
	prefs.SetFloat(prefKeyWindowHeight, float64(size.Height))
}

// --- Menus & File Dialogs ---

func (m *App) showOpenFilesMenu() {
	tr := m.tr()
	menu := fyne.NewMenu("",
		fyne.NewMenuItem(tr.AddAudioFile, func() {
			m.openSingleFileDialog()
		}),
		fyne.NewMenuItem(tr.AddFolder, func() {
			m.openFolderDialog()
		}),
		fyne.NewMenuItem(tr.AddYouTubeURL, func() {
			m.showYouTubeDialog()
		}),
		fyne.NewMenuItemSeparator(),
		m.buildThemeSubmenuItem(),
	)

	pop := widget.NewPopUpMenu(menu, m.win.Canvas())
	btnPos := m.fyneApp.Driver().AbsolutePositionForObject(m.openFilesBtn)
	popH := pop.MinSize().Height
	showPos := fyne.NewPos(btnPos.X, btnPos.Y-popH-6)
	if showPos.Y < 8 {
		showPos.Y = btnPos.Y + m.openFilesBtn.Size().Height + 4
	}
	pop.ShowAtPosition(showPos)
}

func (m *App) showPlayerContextMenu(absPos fyne.Position) {
	tr := m.tr()
	sidebarLabel := tr.HidePlaylist
	if !m.splitLayout.showLeft {
		sidebarLabel = tr.ShowPlaylist
	}
	fsLabel := tr.EnterFullscreen
	if m.win.FullScreen() {
		fsLabel = tr.ExitFullscreen
	}

	menu := fyne.NewMenu("",
		fyne.NewMenuItem(tr.AddAudioFile, func() { m.openSingleFileDialog() }),
		fyne.NewMenuItem(tr.AddFolder, func() { m.openFolderDialog() }),
		fyne.NewMenuItem(tr.AddYouTubeURL, func() { m.showYouTubeDialog() }),
		fyne.NewMenuItemSeparator(),
		m.buildThemeSubmenuItem(),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem(tr.SettingsMenu, func() { m.showSettingsDialog() }),
		fyne.NewMenuItem(sidebarLabel, func() { m.setSidebarVisible(!m.splitLayout.showLeft) }),
		fyne.NewMenuItem(fsLabel, func() { m.toggleFullscreen() }),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem(tr.QuitMelos, func() { m.win.Close() }),
	)
	pop := widget.NewPopUpMenu(menu, m.win.Canvas())
	pop.ShowAtPosition(absPos)
}

func (m *App) buildThemeSubmenuItem() *fyne.MenuItem {
	tr := m.tr()
	cur := m.melosTheme.Mode()
	itemAuto := fyne.NewMenuItem(tr.ThemeSystem, func() { m.setThemeMode(ThemeAuto, true) })
	itemAuto.Checked = cur == ThemeAuto
	itemLight := fyne.NewMenuItem(tr.ThemeLight, func() { m.setThemeMode(ThemeLight, true) })
	itemLight.Checked = cur == ThemeLight
	itemDark := fyne.NewMenuItem(tr.ThemeDark, func() { m.setThemeMode(ThemeDark, true) })
	itemDark.Checked = cur == ThemeDark

	itemDynamic := fyne.NewMenuItem(tr.MatchCoverColorsMenu, func() { m.toggleDynamicColors() })
	itemDynamic.Checked = m.melosTheme.DynamicColorsEnabled()

	itemBlur := fyne.NewMenuItem(tr.WindowBlurMenu, func() { m.toggleWindowBlur() })
	itemBlur.Checked = m.windowBlurEnabled

	parent := fyne.NewMenuItem(tr.Appearance, nil)
	parent.ChildMenu = fyne.NewMenu("",
		itemAuto,
		itemLight,
		itemDark,
		fyne.NewMenuItemSeparator(),
		itemDynamic,
		itemBlur,
	)
	return parent
}

func (m *App) openSingleFileDialog() {
	fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
		if err != nil {
			dialog.ShowError(err, m.win)
			return
		}
		if reader == nil {
			return
		}
		path := filepath.FromSlash(reader.URI().Path())
		_ = reader.Close()
		if path != "" {
			m.saveLastDir(filepath.Dir(path))
			m.addInputs([]string{path})
		}
	}, m.win)
	fd.SetFilter(storage.NewExtensionFileFilter([]string{".mp3", ".wav", ".flac", ".ogg", ".m4a"}))
	m.applyLastDir(fd)
	fd.Show()
}

func (m *App) openFolderDialog() {
	fd := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, m.win)
			return
		}
		if uri == nil {
			return
		}
		path := filepath.FromSlash(uri.Path())
		if path != "" {
			m.saveLastDir(path)
			m.addInputs([]string{path})
		}
	}, m.win)
	m.applyLastDir(fd)
	fd.Show()
}

func (m *App) saveLastDir(dir string) {
	if dir != "" {
		m.fyneApp.Preferences().SetString(prefKeyLastDir, dir)
	}
}

func (m *App) applyLastDir(fd *dialog.FileDialog) {
	dir := m.fyneApp.Preferences().String(prefKeyLastDir)
	if dir == "" {
		return
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return
	}
	if lister, err := storage.ListerForURI(storage.NewFileURI(dir)); err == nil {
		fd.SetLocation(lister)
	}
}

// --- Queue Actions ---

func (m *App) addInputs(inputs []string) {
	var localInputs []string
	var ytURLs []string
	for _, in := range inputs {
		if youtube.IsYouTubeURL(in) {
			ytURLs = append(ytURLs, in)
		} else {
			localInputs = append(localInputs, in)
		}
	}

	paths := playlist.CollectAudioPaths(localInputs)
	if len(paths) == 0 && len(ytURLs) == 0 {
		m.showToast(m.tr().ToastNoSupportedFiles)
		return
	}

	if len(paths) > 0 {
		wasEmpty := m.queue.Len() == 0
		prevLen := m.queue.Len()
		added := m.queue.AddPaths(paths)
		if len(added) > 0 {
			m.refreshFilteredList()
			m.enqueueMetaJobs(added)

			if wasEmpty || (!m.engine.HasTrack() && !m.loadingTrack.Load()) {
				m.playIndex(prevLen)
			}
		}
	}

	for _, rawURL := range ytURLs {
		u := rawURL
		go func() {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				select {
				case <-m.done:
					cancel()
				case <-ctx.Done():
				}
			}()
			tracks, startVideoID, err := m.yt.ResolveURL(ctx, u)
			if err != nil || len(tracks) == 0 {
				if err != nil && !errors.Is(err, context.Canceled) {
					fyne.Do(func() {
						m.showToast(fmt.Sprintf(m.tr().ToastYouTubeErrorFmt, err.Error()))
					})
				}
				return
			}
			fyne.Do(func() {
				m.addYouTubeTracks(tracks, startVideoID)
			})
		}()
	}
}

func (m *App) addYouTubeTracks(tracks []youtube.TrackMeta, startVideoID string) {
	if len(tracks) == 0 {
		return
	}

	wasEmpty := m.queue.Len() == 0
	items := make([]playlist.RemoteTrackInput, 0, len(tracks))
	for _, t := range tracks {
		items = append(items, playlist.RemoteTrackInput{
			VideoID:   t.VideoID,
			SourceURL: t.SourceURL,
			ThumbURL:  t.ThumbURL,
			Title:     t.Title,
			Artist:    t.Artist,
			Album:     t.Album,
			Duration:  t.Duration,
		})
	}

	added := m.queue.AddRemoteTracks(items)
	if len(added) == 0 {
		return
	}

	m.refreshFilteredList()
	m.enqueueMetaJobs(added)

	tr := m.tr()
	if len(added) == 1 {
		m.showToast(tr.ToastYouTubeAddedOne)
	} else {
		m.showToast(fmt.Sprintf(tr.ToastYouTubeAddedManyFmt, len(added)))
	}

	if wasEmpty || (!m.engine.HasTrack() && !m.loadingTrack.Load()) {
		targetID := added[0].ID
		if startVideoID != "" {
			for _, t := range added {
				if t.VideoID == startVideoID {
					targetID = t.ID
					break
				}
			}
		}
		if idx := m.queue.IndexByID(targetID); idx >= 0 {
			m.playIndex(idx)
		}
	}
}

func (m *App) enqueueMetaJobs(tracks []*playlist.Track) {
	for _, t := range tracks {
		select {
		case m.metaJobs <- t:
		default:
			go func(tr *playlist.Track) {
				select {
				case m.metaJobs <- tr:
				case <-m.done:
				}
			}(t)
		}
	}
}

func (m *App) showTrackContextMenu(queueIdx int, absPos fyne.Position) {
	tr := m.tr()
	menu := fyne.NewMenu("",
		fyne.NewMenuItem(tr.PlayTrack, func() {
			m.playIndex(queueIdx)
		}),
		fyne.NewMenuItem(tr.RemoveFromQueue, func() {
			m.removeTrackAt(queueIdx)
		}),
	)
	pop := widget.NewPopUpMenu(menu, m.win.Canvas())
	pop.ShowAtPosition(absPos)
}

func (m *App) removeTrackAt(queueIdx int) {
	wasPlaying := m.engine.IsPlaying() || m.loadingTrack.Load()
	removedActive := m.queue.RemoveAt(queueIdx)
	m.refreshFilteredList()

	if m.queue.Len() == 0 {
		m.cancelPendingLoad()
		m.engine.Close()
		ClearArtworkCache()
		m.resetNowPlaying()
		return
	}

	if removedActive {
		m.cancelPendingLoad()
		_, curIdx := m.queue.Current()
		if curIdx >= 0 && wasPlaying {
			m.playIndex(curIdx)
		} else {
			m.engine.Close()
			if cur, _ := m.queue.Current(); cur != nil {
				m.applyNowPlayingTrack(cur)
			}
			m.setPlayingIcon(false)
			m.seekBar.SetEnabled(false)
			m.elapsedTxt.Text = "00:00"
			m.elapsedTxt.Refresh()
		}
	}
}

func (m *App) clearQueue() {
	if m.queue.Len() == 0 {
		return
	}
	m.cancelPendingLoad()
	m.engine.Close()
	m.yt.ClearCache()
	m.queue.Clear()
	ClearArtworkCache()
	m.searchBox.SetText("")
	m.searchQuery = ""
	m.refreshFilteredList()
	m.resetNowPlaying()
}

// --- Playback Controls ---

func (m *App) cancelPendingLoad() {
	m.playGen.Add(1)
	m.loadingTrack.Store(false)
	m.loadCancelMu.Lock()
	if m.loadCancel != nil {
		m.loadCancel()
		m.loadCancel = nil
	}
	m.loadCancelMu.Unlock()
}

func (m *App) setPendingLoadCancel(cancel context.CancelFunc) {
	m.loadCancelMu.Lock()
	if m.loadCancel != nil {
		m.loadCancel()
	}
	m.loadCancel = cancel
	m.loadCancelMu.Unlock()
}

func (m *App) playIndex(queueIdx int) {
	track := m.queue.SetCurrent(queueIdx)
	if track == nil {
		return
	}

	m.cancelPendingLoad()
	gen := m.playGen.Load()

	if track.IsRemote() {
		m.playRemoteTrack(queueIdx, track, gen)
		return
	}

	dur, err := m.engine.LoadAndPlay(track.Path)
	if err != nil {
		dialog.ShowError(err, m.win)
		return
	}

	if dur > 0 {
		m.queue.SetTrackDuration(track.ID, dur)
		track.Duration = dur
	}

	// Prioritize metadata & artwork loading for the active track if not loaded yet.
	if !track.MetaLoaded {
		cp := *track
		go m.enrichTrack(&cp)
	}

	m.applyNowPlayingTrack(track)
	m.seekBar.SetEnabled(dur > 0)
	m.seekBar.SetProgress(0)
	m.elapsedTxt.Text = "00:00"
	m.elapsedTxt.Refresh()
	m.durationTxt.Text = formatDuration(dur)
	m.durationTxt.Refresh()
	m.setPlayingIcon(true)
	m.trackList.Refresh()

	if visIdx := m.visibleIndexForQueue(queueIdx); visIdx >= 0 {
		m.trackList.ScrollTo(visIdx)
	}
}

func (m *App) playRemoteTrack(queueIdx int, track *playlist.Track, gen uint64) {
	// Stop current audio cleanly while connecting to YouTube.
	m.engine.Close()
	m.loadingTrack.Store(true)

	// Prioritize thumbnail & dynamic cover color loading immediately.
	if !track.MetaLoaded {
		cp := *track
		go m.enrichTrack(&cp)
	}

	m.applyNowPlayingTrack(track)
	m.seekBar.SetEnabled(false)
	m.seekBar.SetProgress(0)
	m.elapsedTxt.Text = "00:00"
	m.elapsedTxt.Refresh()
	m.durationTxt.Text = formatDuration(track.Duration)
	m.durationTxt.Refresh()
	m.setPlayingIcon(false)
	m.trackList.Refresh()
	m.showToast(m.tr().ToastYouTubeConnecting)

	if visIdx := m.visibleIndexForQueue(queueIdx); visIdx >= 0 {
		m.trackList.ScrollTo(visIdx)
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.setPendingLoadCancel(cancel)

	trackCopy := *track
	go func() {
		defer cancel()

		res, err := m.yt.OpenAudioStream(ctx, trackCopy.VideoID)
		if err != nil {
			m.finishRemoteLoadError(gen, err)
			return
		}

		if m.playGen.Load() != gen {
			if res.Cancel != nil {
				res.Cancel()
			}
			if res.Closer != nil {
				_ = res.Closer.Close()
			}
			return
		}

		fallbackDur := res.Duration
		if fallbackDur <= 0 {
			fallbackDur = trackCopy.Duration
		}

		// Propagate cancellation into the progressive stream while waiting/decoding headers.
		var stopAbort func() bool
		if res.Cancel != nil {
			stopAbort = context.AfterFunc(ctx, res.Cancel)
		}

		// For M4A fallback streams that are not yet cached, wait until the temp file
		// completes so MP4/fMP4 box scanning sees all fragments reliably.
		if res.Format == youtube.FormatM4AAAC && res.WaitComplete != nil {
			if werr := res.WaitComplete(ctx); werr != nil {
				if stopAbort != nil {
					stopAbort()
				}
				if res.Cancel != nil {
					res.Cancel()
				}
				if res.Closer != nil {
					_ = res.Closer.Close()
				}
				m.finishRemoteLoadError(gen, werr)
				return
			}
		}

		codec := audio.StreamCodecWebMOpus
		if res.Format == youtube.FormatM4AAAC {
			codec = audio.StreamCodecM4A
		}
		decoded, decErr := audio.DecodeStream(codec, res.Reader, res.Closer, fallbackDur)
		if stopAbort != nil {
			stopAbort()
		}
		if decErr != nil {
			if res.Cancel != nil {
				res.Cancel()
			}
			if res.Closer != nil {
				_ = res.Closer.Close()
			}
			m.finishRemoteLoadError(gen, decErr)
			return
		}

		if m.playGen.Load() != gen {
			if res.Cancel != nil {
				res.Cancel()
			}
			_ = decoded.Close()
			return
		}
		select {
		case <-m.done:
			if res.Cancel != nil {
				res.Cancel()
			}
			_ = decoded.Close()
			return
		default:
		}

		// Hand off playback on the UI thread so playGen validation and LoadAndPlayDecoded
		// are strictly serialized with playIndex, clearQueue, removeTrackAt, and SetOnClosed.
		fyne.Do(func() {
			select {
			case <-m.done:
				if res.Cancel != nil {
					res.Cancel()
				}
				_ = decoded.Close()
				return
			default:
			}
			if m.playGen.Load() != gen {
				if res.Cancel != nil {
					res.Cancel()
				}
				_ = decoded.Close()
				return
			}

			dur, playErr := m.engine.LoadAndPlayDecoded(decoded, res.Cancel)
			if playErr != nil {
				m.loadingTrack.Store(false)
				m.setPlayingIcon(false)
				m.seekBar.SetEnabled(false)
				m.showToast(fmt.Sprintf(m.tr().ToastYouTubeErrorFmt, playErr.Error()))
				return
			}
			if dur <= 0 {
				dur = fallbackDur
			}
			if dur > 0 {
				m.queue.SetTrackDuration(trackCopy.ID, dur)
			}

			m.loadingTrack.Store(false)
			m.seekBar.SetEnabled(dur > 0)
			m.seekBar.SetProgress(0)
			m.elapsedTxt.Text = "00:00"
			m.elapsedTxt.Refresh()
			m.durationTxt.Text = formatDuration(dur)
			m.durationTxt.Refresh()
			m.setPlayingIcon(true)
			m.eqActive.Store(true)
			m.trackList.Refresh()
		})
	}()
}

func (m *App) finishRemoteLoadError(gen uint64, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	select {
	case <-m.done:
		return
	default:
	}
	fyne.Do(func() {
		if m.playGen.Load() != gen {
			return
		}
		m.loadingTrack.Store(false)
		m.setPlayingIcon(false)
		m.seekBar.SetEnabled(false)
		m.showToast(fmt.Sprintf(m.tr().ToastYouTubeErrorFmt, err.Error()))
	})
}

func (m *App) handleTrackRowClicked(queueIdx int) {
	_, curIdx := m.queue.Current()
	if queueIdx == curIdx && m.engine.HasTrack() {
		m.togglePlayPause()
		return
	}
	m.playIndex(queueIdx)
}

func (m *App) togglePlayPause() {
	if m.loadingTrack.Load() {
		return
	}
	if !m.engine.HasTrack() {
		if m.queue.Len() > 0 {
			_, curIdx := m.queue.Current()
			if curIdx < 0 {
				curIdx = 0
			}
			m.playIndex(curIdx)
		}
		return
	}

	playing := m.engine.TogglePlayPause()
	m.setPlayingIcon(playing)
	m.eqActive.Store(true)
}

func (m *App) nextTrack(auto bool) {
	track, idx := m.queue.Next(auto)
	if track == nil || idx < 0 {
		m.engine.Close()
		m.setPlayingIcon(false)
		m.seekBar.SetProgress(0)
		m.seekBar.SetEnabled(false)
		m.elapsedTxt.Text = "00:00"
		m.elapsedTxt.Refresh()
		m.trackList.Refresh()
		return
	}
	m.playIndex(idx)
}

func (m *App) previousTrack() {
	if m.queue.Len() == 0 {
		return
	}
	if m.engine.HasTrack() && m.engine.Position() > 3*time.Second {
		_ = m.engine.SeekFraction(0)
		m.updatePlaybackClock()
		return
	}
	_, idx := m.queue.Previous()
	if idx >= 0 {
		m.playIndex(idx)
	}
}

func (m *App) adjustVolume(delta float64) {
	vol, _ := m.engine.Volume()
	vol = clamp01(vol + delta)
	m.engine.SetVolume(vol)
	m.fyneApp.Preferences().SetFloat(prefKeyVolume, vol)
	m.showToast(fmt.Sprintf(m.tr().ToastVolumeFmt, int(math.Round(vol*100))))
}

func (m *App) cycleRepeat() {
	mode := m.queue.CycleRepeat()
	m.fyneApp.Preferences().SetInt(prefKeyRepeat, int(mode))
	m.repeatBtn.SetIconGetter(m.repeatIconGetter(mode))
	tr := m.tr()
	switch mode {
	case playlist.RepeatOff:
		m.showToast(tr.ToastRepeatOff)
	case playlist.RepeatAll:
		m.showToast(tr.ToastRepeatAll)
	case playlist.RepeatOne:
		m.showToast(tr.ToastRepeatOne)
	}
}

func (m *App) toggleShuffle() {
	on := m.queue.ToggleShuffle()
	m.fyneApp.Preferences().SetBool(prefKeyShuffle, on)
	m.shuffleBtn.SetIconGetter(m.shuffleIconGetter(on))
	if on {
		m.showToast(m.tr().ToastShuffleOn)
	} else {
		m.showToast(m.tr().ToastShuffleOff)
	}
}

// --- UI Sync Helpers ---

func (m *App) setPlayingIcon(playing bool) {
	if playing {
		m.playPauseBtn.SetIconGetter(func(ic *IconSet) fyne.Resource { return ic.Pause })
	} else {
		m.playPauseBtn.SetIconGetter(func(ic *IconSet) fyne.Resource { return ic.Play })
	}
}

func (m *App) repeatIconGetter(mode playlist.RepeatMode) func(*IconSet) fyne.Resource {
	switch mode {
	case playlist.RepeatAll:
		return func(ic *IconSet) fyne.Resource { return ic.RepeatActive }
	case playlist.RepeatOne:
		return func(ic *IconSet) fyne.Resource { return ic.RepeatOneActive }
	default:
		return func(ic *IconSet) fyne.Resource { return ic.Repeat }
	}
}

func (m *App) shuffleIconGetter(active bool) func(*IconSet) fyne.Resource {
	if active {
		return func(ic *IconSet) fyne.Resource { return ic.ShuffleActive }
	}
	return func(ic *IconSet) fyne.Resource { return ic.Shuffle }
}

func (m *App) applyNowPlayingTrack(track *playlist.Track) {
	if track == nil {
		m.resetNowPlaying()
		return
	}

	cover := track.CoverImage
	if cover == nil {
		_, cover = DefaultArtwork()
	}
	if m.coverImg.Image != cover {
		m.coverImg.Image = cover
		m.coverImg.Refresh()
	}

	m.playerLayout.fullTitle = track.Title
	m.playerLayout.fullArt = m.displayArtist(track.Artist)
	m.playerPane.Refresh()

	if dur := m.engine.Duration(); dur > 0 {
		m.durationTxt.Text = formatDuration(dur)
		m.durationTxt.Refresh()
	} else if track.Duration > 0 {
		m.durationTxt.Text = formatDuration(track.Duration)
		m.durationTxt.Refresh()
	}

	m.setCoverAccent(track.AccentColor, track.HasAccent)
	m.win.SetTitle(fmt.Sprintf("%s — Melos", track.Title))
}

func (m *App) resetNowPlaying() {
	_, defaultCover := DefaultArtwork()
	m.coverImg.Image = defaultCover
	m.coverImg.Refresh()

	m.playerLayout.fullTitle = "Melos"
	m.playerLayout.fullArt = m.tr().IdleSubtitle
	m.playerPane.Refresh()

	m.elapsedTxt.Text = "00:00"
	m.elapsedTxt.Refresh()
	m.durationTxt.Text = "00:00"
	m.durationTxt.Refresh()

	m.seekBar.SetEnabled(false)
	m.seekBar.SetProgress(0)
	m.setPlayingIcon(false)
	m.setCoverAccent(color.NRGBA{}, false)
	m.win.SetTitle("Melos")
}

func (m *App) updatePlaybackClock() {
	pos := m.engine.Position()
	dur := m.engine.Duration()
	if dur <= 0 {
		return
	}
	if pos > dur {
		pos = dur
	}
	if el := formatDuration(pos); m.elapsedTxt.Text != el {
		m.elapsedTxt.Text = el
		m.elapsedTxt.Refresh()
	}
	if du := formatDuration(dur); m.durationTxt.Text != du {
		m.durationTxt.Text = du
		m.durationTxt.Refresh()
	}
	m.seekBar.SetProgress(float64(pos) / float64(dur))
}

func (m *App) currentEqLevels32() [3]float32 {
	return [3]float32{
		float32(m.eqLevels[0]),
		float32(m.eqLevels[1]),
		float32(m.eqLevels[2]),
	}
}

func (m *App) stepEqualizerFrame(dt float64, playing bool) {
	var targets [3]float64
	if playing {
		m.eqTime += dt
		t := m.eqTime
		bLow, bMid, bHigh := m.engine.AudioBands()

		// Multi-harmonic organic rhythm blended with real-time 3-band audio energy
		w0 := 0.5 + 0.5*(0.62*math.Sin(t*8.6)+0.38*math.Sin(t*14.1+0.7))
		w1 := 0.5 + 0.5*(0.58*math.Sin(t*11.4+1.8)+0.42*math.Sin(t*17.3+2.9))
		w2 := 0.5 + 0.5*(0.62*math.Sin(t*9.8+3.5)+0.38*math.Sin(t*15.5+1.3))

		energy := (bLow + bMid + bHigh) / 3.0
		if energy > 0.015 {
			targets[0] = clamp01(0.12 + bLow*0.64 + w0*(0.18+bMid*0.24))
			targets[1] = clamp01(0.14 + bMid*0.66 + w1*(0.20+bLow*0.22))
			targets[2] = clamp01(0.12 + bHigh*0.62 + w2*(0.20+bMid*0.24))
		} else {
			targets[0] = 0.16 + 0.16*w0
			targets[1] = 0.14 + 0.18*w1
			targets[2] = 0.15 + 0.16*w2
		}

		attack := 1.0 - math.Exp(-dt*32.0)
		release := 1.0 - math.Exp(-dt*11.5)
		for i := 0; i < 3; i++ {
			if targets[i] > m.eqLevels[i] {
				m.eqLevels[i] += (targets[i] - m.eqLevels[i]) * attack
			} else {
				m.eqLevels[i] += (targets[i] - m.eqLevels[i]) * release
			}
		}
	} else {
		// Smoothly settle to resting silhouette when paused
		rest := [3]float64{0.24, 0.12, 0.19}
		ease := 1.0 - math.Exp(-dt*15.0)
		settled := true
		for i := 0; i < 3; i++ {
			diff := rest[i] - m.eqLevels[i]
			if math.Abs(diff) > 0.004 {
				m.eqLevels[i] += diff * ease
				settled = false
			} else {
				m.eqLevels[i] = rest[i]
			}
		}
		if settled {
			m.eqActive.Store(false)
		}
	}

	lv32 := m.currentEqLevels32()
	for _, row := range m.mountedRows {
		if row.active {
			row.UpdateEqualizerOnly(lv32)
		}
	}
}

func (m *App) refreshFilteredList() {
	m.filteredIdx = m.queue.FilteredIndices(m.searchQuery)
	m.updateEmptyState()
	m.trackList.Refresh()
}

func (m *App) updateEmptyState() {
	tr := m.tr()
	empty := m.queue.Len() == 0
	m.clearQueueBtn.SetDimmed(empty)

	if empty {
		m.emptyStateLbl.Text = tr.EmptyQueueHint
		m.emptyStateLbl.Refresh()
		m.emptyStateWrap.Show()
	} else if len(m.filteredIdx) == 0 {
		m.emptyStateLbl.Text = tr.NoMatchingTracks
		m.emptyStateLbl.Refresh()
		m.emptyStateWrap.Show()
	} else {
		m.emptyStateWrap.Hide()
	}
}

func (m *App) visibleIndexForQueue(queueIdx int) int {
	for i, idx := range m.filteredIdx {
		if idx == queueIdx {
			return i
		}
	}
	return -1
}

func (m *App) setSidebarVisible(visible bool) {
	m.splitLayout.showLeft = visible
	if visible {
		m.showSidebarBtn.Hide()
	} else {
		m.showSidebarBtn.Show()
	}
	m.splitRoot.Refresh()
}

func (m *App) toggleFullscreen() {
	next := !m.win.FullScreen()
	m.win.SetFullScreen(next)
	for _, b := range m.frameBorders {
		if next {
			b.Hide()
		} else {
			b.Show()
		}
	}
	if m.resizeLayout != nil {
		m.resizeLayout.disabled = next
	}
	if m.windowRoot != nil {
		m.windowRoot.Refresh()
	}
	if next {
		m.expandBtn.SetIconGetter(func(ic *IconSet) fyne.Resource { return ic.Collapse })
	} else {
		m.expandBtn.SetIconGetter(func(ic *IconSet) fyne.Resource { return ic.Expand })
	}
	m.winEffects.Invalidate()
	m.syncWindowEffects(true)
}

func (m *App) showToast(msg string) {
	m.toastGen++
	gen := m.toastGen

	m.toast.SetText(msg)
	m.toast.Show()
	m.playerPane.Refresh()

	go func() {
		time.Sleep(1300 * time.Millisecond)
		fyne.Do(func() {
			if m.toastGen == gen {
				m.toast.Hide()
			}
		})
	}()
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSec := int(d.Seconds())
	mins := totalSec / 60
	secs := totalSec % 60
	return fmt.Sprintf("%02d:%02d", mins, secs)
}
