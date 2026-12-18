package ui

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/widget"

	"melos/internal/audio"
	"melos/internal/playlist"
)

const (
	prefKeyTheme   = "theme_mode"
	prefKeyVolume  = "volume"
	prefKeyLastDir = "last_dir"
	prefKeyRepeat  = "repeat_mode"
	prefKeyShuffle = "shuffle"
)

// App coordinates the Melos desktop window, audio engine, playlist queue, and live theme state.
type App struct {
	fyneApp    fyne.App
	win        fyne.Window
	melosTheme *MelosTheme

	engine *audio.Engine
	queue  *playlist.Queue

	// Filtered view of queue indices
	filteredIdx []int
	searchQuery string

	// Animation & lifecycle
	eqPhase    float64
	done       chan struct{}
	closeOnce  sync.Once
	metaJobs   chan *playlist.Track
	settingsCh chan fyne.Settings

	// Toast timer
	toastGen uint64

	// Split & player layouts
	splitLayout  *splitPaneLayout
	splitRoot    *fyne.Container
	playerLayout *playerPaneLayout
	playerPane   *fyne.Container

	// Surfaces & dividers updated on live theme changes
	toolbarBG      *canvas.Rectangle
	toolbarDivider *canvas.Rectangle
	listBG         *canvas.Rectangle
	footerBG       *canvas.Rectangle
	footerDivider  *canvas.Rectangle
	vertDivider    *canvas.Rectangle
	playerBackdrop *playerBackdrop

	// Left pane widgets
	closeSidebarBtn *iconButton
	searchBox       *searchBox
	repeatBtn       *iconButton
	shuffleBtn      *iconButton
	trackList       *widget.List
	emptyStateLbl   *canvas.Text
	emptyStateWrap  *fyne.Container
	openFilesBtn    *footerButton
	clearQueueBtn   *footerButton

	// Right pane widgets
	showSidebarBtn *iconButton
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

// NewApp creates and configures the Melos UI application.
func NewApp(a fyne.App, initialPaths []string) *App {
	savedTheme := ThemeMode(a.Preferences().StringWithFallback(prefKeyTheme, string(ThemeAuto)))
	mt := NewMelosTheme(savedTheme)
	a.Settings().SetTheme(mt)

	w := a.NewWindow("Melos")
	w.SetIcon(iconApp)
	w.SetPadded(false)
	w.Resize(fyne.NewSize(920, 636))
	w.CenterOnScreen()

	m := &App{
		fyneApp:    a,
		win:        w,
		melosTheme: mt,
		engine:     audio.NewEngine(),
		queue:      playlist.NewQueue(),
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

func (m *App) restorePreferences() {
	prefs := m.fyneApp.Preferences()
	vol := prefs.FloatWithFallback(prefKeyVolume, 1.0)
	m.engine.SetVolume(vol)

	rep := prefs.IntWithFallback(prefKeyRepeat, int(playlist.RepeatOff))
	for int(m.queue.Repeat()) != rep && rep >= 0 && rep <= 2 {
		m.queue.CycleRepeat()
	}

	if prefs.BoolWithFallback(prefKeyShuffle, false) {
		m.queue.ToggleShuffle()
	}
}

func (m *App) buildUI() {
	p := ActivePalette()

	// --- Left Pane: Toolbar ---
	m.closeSidebarBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Close },
		fyne.NewSize(30, 30), fyne.NewSize(16, 16),
		func() { m.setSidebarVisible(false) },
	)

	m.searchBox = newSearchBox("Search titles in playlist", func(q string) {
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
	m.toolbarBG = canvas.NewRectangle(p.ToolbarBG)
	toolbarInner := container.New(&toolbarLayout{}, m.closeSidebarBtn, m.searchBox, rightToolbarBtns)
	m.toolbarDivider = canvas.NewRectangle(p.Divider)
	m.toolbarDivider.SetMinSize(fyne.NewSize(0, 1))
	toolbar := container.NewBorder(nil, m.toolbarDivider, nil, nil, container.NewStack(m.toolbarBG, toolbarInner))

	// --- Left Pane: Track List ---
	m.trackList = widget.NewList(
		func() int {
			return len(m.filteredIdx)
		},
		func() fyne.CanvasObject {
			return newTrackRow(func(queueIdx int, pos fyne.Position) {
				m.showTrackContextMenu(queueIdx, pos)
			})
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
			isPlaying := isActive && m.engine.IsPlaying()

			row := obj.(*trackRow)
			row.Update(qIdx, track.Title, track.Artist, track.ThumbImage, isActive, isPlaying, m.eqPhase)
		},
	)
	m.trackList.HideSeparators = true
	m.trackList.OnSelected = func(id widget.ListItemID) {
		m.trackList.UnselectAll()
		if id < 0 || id >= len(m.filteredIdx) {
			return
		}
		qIdx := m.filteredIdx[id]
		_, curIdx := m.queue.Current()
		if qIdx == curIdx && m.engine.HasTrack() {
			m.togglePlayPause()
			return
		}
		m.playIndex(qIdx)
	}

	themedList := container.NewThemeOverride(m.trackList, &transparentListTheme{})
	m.listBG = canvas.NewRectangle(p.ListBG)
	m.emptyStateLbl = canvas.NewText("Drop audio files here or click Open Files...", p.TextMuted)
	m.emptyStateLbl.TextSize = 13.5
	m.emptyStateLbl.Alignment = fyne.TextAlignCenter
	m.emptyStateWrap = container.NewCenter(m.emptyStateLbl)

	listStack := container.NewStack(m.listBG, themedList, m.emptyStateWrap)

	// --- Left Pane: Footer ---
	m.openFilesBtn = newFooterButton(
		"Open Files...",
		func(ic *IconSet) fyne.Resource { return ic.Folder },
		func() { m.showOpenFilesMenu() },
	)
	m.clearQueueBtn = newFooterButton(
		"Clear Queue",
		func(ic *IconSet) fyne.Resource { return ic.Broom },
		func() { m.clearQueue() },
	)

	m.footerBG = canvas.NewRectangle(p.ToolbarBG)
	footerInner := container.New(&footerLayout{}, m.openFilesBtn, m.clearQueueBtn)
	m.footerDivider = canvas.NewRectangle(p.Divider)
	m.footerDivider.SetMinSize(fyne.NewSize(0, 1))
	footer := container.NewBorder(m.footerDivider, nil, nil, nil, container.NewStack(m.footerBG, footerInner))

	leftPane := container.NewBorder(toolbar, footer, nil, nil, listStack)

	// --- Vertical Split Divider ---
	m.vertDivider = canvas.NewRectangle(p.Divider)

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
	)

	m.showSidebarBtn = newIconButton(
		func(ic *IconSet) fyne.Resource { return ic.Sidebar },
		fyne.NewSize(34, 34), fyne.NewSize(19, 19),
		func() { m.setSidebarVisible(true) },
	)
	m.showSidebarBtn.Hide()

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

	m.artistTxt = canvas.NewText("Open audio files to start listening", p.TextSecondary)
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
		fullArt:   "Open audio files to start listening",
	}

	m.playerPane = container.New(m.playerLayout,
		m.playerBackdrop,
		m.showSidebarBtn,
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

	// --- Root Split Container ---
	m.splitLayout = &splitPaneLayout{showLeft: true}
	m.splitRoot = container.New(m.splitLayout, leftPane, m.vertDivider, m.playerPane)

	m.win.SetContent(m.splitRoot)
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

	// Global keyboard shortcuts when not typing in search box
	m.win.Canvas().SetOnTypedKey(func(ev *fyne.KeyEvent) {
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
				m.showToast("Muted")
			} else {
				vol, _ := m.engine.Volume()
				m.showToast(fmt.Sprintf("Volume %d%%", int(math.Round(vol*100))))
			}
		case fyne.KeyR:
			m.cycleRepeat()
		case fyne.KeyS:
			m.toggleShuffle()
		case fyne.KeyT:
			m.cycleThemeMode()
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
			close(m.done)
			m.engine.Close()
		})
	})
}

func (m *App) startBackgroundWorkers() {
	// Smooth progress & equalizer animation loop (100ms)
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-m.done:
				return
			case <-ticker.C:
				if !m.engine.IsPlaying() {
					continue
				}
				fyne.Do(func() {
					m.eqPhase += 0.28
					m.updatePlaybackClock()
					m.refreshActiveVisibleRow()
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
}

func (m *App) enrichTrack(track *playlist.Track) {
	if track == nil {
		return
	}
	meta := audio.ReadMetadata(track.Path)
	thumb, cover := PrepareArtworkCached(meta.CoverHash, meta.Cover)
	updated := m.queue.UpdateTrackMetadata(
		track.ID,
		meta.Title,
		meta.Artist,
		meta.Album,
		meta.Duration,
		thumb,
		cover,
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

// --- Theme Management ---

func (m *App) setThemeMode(mode ThemeMode, notify bool) {
	mt := NewMelosTheme(mode)
	m.melosTheme = mt
	m.fyneApp.Preferences().SetString(prefKeyTheme, string(mode))
	// Passing a fresh theme instance guarantees Fyne refreshes all native widgets & dialogs immediately.
	m.fyneApp.Settings().SetTheme(mt)
	m.applyThemeVisuals()

	if notify {
		switch mode {
		case ThemeLight:
			m.showToast("Theme: Light")
		case ThemeDark:
			m.showToast("Theme: Dark")
		default:
			m.showToast("Theme: System")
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

func (m *App) applyThemeVisuals() {
	p := ActivePalette()

	m.toolbarBG.FillColor = p.ToolbarBG
	m.toolbarBG.Refresh()
	m.toolbarDivider.FillColor = p.Divider
	m.toolbarDivider.Refresh()
	m.listBG.FillColor = p.ListBG
	m.listBG.Refresh()
	m.footerBG.FillColor = p.ToolbarBG
	m.footerBG.Refresh()
	m.footerDivider.FillColor = p.Divider
	m.footerDivider.Refresh()
	m.vertDivider.FillColor = p.Divider
	m.vertDivider.Refresh()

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

	m.playerBackdrop.Refresh()
	m.closeSidebarBtn.Refresh()
	m.searchBox.Refresh()
	m.repeatBtn.Refresh()
	m.shuffleBtn.Refresh()
	m.openFilesBtn.Refresh()
	m.clearQueueBtn.Refresh()
	m.showSidebarBtn.Refresh()
	m.expandBtn.Refresh()
	m.seekBar.Refresh()
	m.prevBtn.Refresh()
	m.playPauseBtn.Refresh()
	m.nextBtn.Refresh()
	m.toast.Refresh()
	m.trackList.Refresh()
}

// --- Menus & File Dialogs ---

func (m *App) showOpenFilesMenu() {
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Add Audio File...", func() {
			m.openSingleFileDialog()
		}),
		fyne.NewMenuItem("Add Folder...", func() {
			m.openFolderDialog()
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
	sidebarLabel := "Hide Playlist"
	if !m.splitLayout.showLeft {
		sidebarLabel = "Show Playlist"
	}
	fsLabel := "Enter Fullscreen"
	if m.win.FullScreen() {
		fsLabel = "Exit Fullscreen"
	}

	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Add Audio File...", func() { m.openSingleFileDialog() }),
		fyne.NewMenuItem("Add Folder...", func() { m.openFolderDialog() }),
		fyne.NewMenuItemSeparator(),
		m.buildThemeSubmenuItem(),
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem(sidebarLabel, func() { m.setSidebarVisible(!m.splitLayout.showLeft) }),
		fyne.NewMenuItem(fsLabel, func() { m.toggleFullscreen() }),
	)
	pop := widget.NewPopUpMenu(menu, m.win.Canvas())
	pop.ShowAtPosition(absPos)
}

func (m *App) buildThemeSubmenuItem() *fyne.MenuItem {
	cur := m.melosTheme.Mode()
	itemAuto := fyne.NewMenuItem("System", func() { m.setThemeMode(ThemeAuto, true) })
	itemAuto.Checked = cur == ThemeAuto
	itemLight := fyne.NewMenuItem("Light", func() { m.setThemeMode(ThemeLight, true) })
	itemLight.Checked = cur == ThemeLight
	itemDark := fyne.NewMenuItem("Dark", func() { m.setThemeMode(ThemeDark, true) })
	itemDark.Checked = cur == ThemeDark

	parent := fyne.NewMenuItem("Appearance", nil)
	parent.ChildMenu = fyne.NewMenu("", itemAuto, itemLight, itemDark)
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
	fd.SetFilter(storage.NewExtensionFileFilter([]string{".mp3", ".wav", ".flac", ".ogg"}))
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
	paths := playlist.CollectAudioPaths(inputs)
	if len(paths) == 0 {
		m.showToast("No supported audio files found")
		return
	}

	wasEmpty := m.queue.Len() == 0
	prevLen := m.queue.Len()
	added := m.queue.AddPaths(paths)
	if len(added) == 0 {
		return
	}

	m.refreshFilteredList()

	for _, t := range added {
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

	if wasEmpty || !m.engine.HasTrack() {
		m.playIndex(prevLen)
	}
}

func (m *App) showTrackContextMenu(queueIdx int, absPos fyne.Position) {
	menu := fyne.NewMenu("",
		fyne.NewMenuItem("Play Track", func() {
			m.playIndex(queueIdx)
		}),
		fyne.NewMenuItem("Remove from Queue", func() {
			m.removeTrackAt(queueIdx)
		}),
	)
	pop := widget.NewPopUpMenu(menu, m.win.Canvas())
	pop.ShowAtPosition(absPos)
}

func (m *App) removeTrackAt(queueIdx int) {
	wasPlaying := m.engine.IsPlaying()
	removedActive := m.queue.RemoveAt(queueIdx)
	m.refreshFilteredList()

	if m.queue.Len() == 0 {
		m.engine.Close()
		ClearArtworkCache()
		m.resetNowPlaying()
		return
	}

	if removedActive {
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
	m.engine.Close()
	m.queue.Clear()
	ClearArtworkCache()
	m.searchBox.SetText("")
	m.searchQuery = ""
	m.refreshFilteredList()
	m.resetNowPlaying()
}

// --- Playback Controls ---

func (m *App) playIndex(queueIdx int) {
	track := m.queue.SetCurrent(queueIdx)
	if track == nil {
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

func (m *App) togglePlayPause() {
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
	m.refreshActiveVisibleRow()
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
	m.showToast(fmt.Sprintf("Volume %d%%", int(math.Round(vol*100))))
}

func (m *App) cycleRepeat() {
	mode := m.queue.CycleRepeat()
	m.fyneApp.Preferences().SetInt(prefKeyRepeat, int(mode))
	m.repeatBtn.SetIconGetter(m.repeatIconGetter(mode))
	switch mode {
	case playlist.RepeatOff:
		m.showToast("Repeat: Off")
	case playlist.RepeatAll:
		m.showToast("Repeat: All")
	case playlist.RepeatOne:
		m.showToast("Repeat: One")
	}
}

func (m *App) toggleShuffle() {
	on := m.queue.ToggleShuffle()
	m.fyneApp.Preferences().SetBool(prefKeyShuffle, on)
	m.shuffleBtn.SetIconGetter(m.shuffleIconGetter(on))
	if on {
		m.showToast("Shuffle: On")
	} else {
		m.showToast("Shuffle: Off")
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
	m.playerLayout.fullArt = track.Artist
	m.playerPane.Refresh()

	if dur := m.engine.Duration(); dur > 0 {
		m.durationTxt.Text = formatDuration(dur)
		m.durationTxt.Refresh()
	} else if track.Duration > 0 {
		m.durationTxt.Text = formatDuration(track.Duration)
		m.durationTxt.Refresh()
	}

	m.win.SetTitle(fmt.Sprintf("%s — Melos", track.Title))
}

func (m *App) resetNowPlaying() {
	_, defaultCover := DefaultArtwork()
	m.coverImg.Image = defaultCover
	m.coverImg.Refresh()

	m.playerLayout.fullTitle = "Melos"
	m.playerLayout.fullArt = "Open audio files to start listening"
	m.playerPane.Refresh()

	m.elapsedTxt.Text = "00:00"
	m.elapsedTxt.Refresh()
	m.durationTxt.Text = "00:00"
	m.durationTxt.Refresh()

	m.seekBar.SetEnabled(false)
	m.seekBar.SetProgress(0)
	m.setPlayingIcon(false)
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
	m.elapsedTxt.Text = formatDuration(pos)
	m.elapsedTxt.Refresh()
	m.durationTxt.Text = formatDuration(dur)
	m.durationTxt.Refresh()
	m.seekBar.SetProgress(float64(pos) / float64(dur))
}

func (m *App) refreshFilteredList() {
	m.filteredIdx = m.queue.FilteredIndices(m.searchQuery)
	m.updateEmptyState()
	m.trackList.Refresh()
}

func (m *App) updateEmptyState() {
	empty := m.queue.Len() == 0
	m.clearQueueBtn.SetDimmed(empty)

	if empty {
		m.emptyStateLbl.Text = "Drop audio files here or click Open Files..."
		m.emptyStateLbl.Refresh()
		m.emptyStateWrap.Show()
	} else if len(m.filteredIdx) == 0 {
		m.emptyStateLbl.Text = "No matching tracks in playlist"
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

func (m *App) refreshActiveVisibleRow() {
	_, curIdx := m.queue.Current()
	if curIdx < 0 {
		return
	}
	if visIdx := m.visibleIndexForQueue(curIdx); visIdx >= 0 {
		m.trackList.RefreshItem(visIdx)
	}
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
	if next {
		m.expandBtn.SetIconGetter(func(ic *IconSet) fyne.Resource { return ic.Collapse })
	} else {
		m.expandBtn.SetIconGetter(func(ic *IconSet) fyne.Resource { return ic.Expand })
	}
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
