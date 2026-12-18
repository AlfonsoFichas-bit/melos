package ui

import (
	"fmt"
	"math"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"melos/internal/playlist"
)

// showSettingsDialog opens Melos's extensible Settings modal with live-applied preferences
// and instant multi-language switching (English, Español, Português).
func (m *App) showSettingsDialog() {
	if m.settingsModal != nil {
		m.settingsModal.Hide()
		m.settingsModal = nil
	}

	tr := m.tr()
	var syncingUI bool

	// --- Modal Header & Close Button ---
	titleLbl := widget.NewLabelWithStyle(tr.SettingsTitle, fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	// --- Section Headers & Field Labels ---
	generalHdr := widget.NewLabelWithStyle(tr.GeneralSection, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	langLbl := widget.NewLabel(tr.LanguageLabel)
	themeLbl := widget.NewLabel(tr.ThemeLabel)
	transpLbl := widget.NewLabel(tr.TransparencyLabel)

	playbackHdr := widget.NewLabelWithStyle(tr.PlaybackSection, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	volLbl := widget.NewLabel(tr.VolumeLabel)
	repeatLbl := widget.NewLabel(tr.RepeatLabel)

	layoutHdr := widget.NewLabelWithStyle(tr.LayoutSection, fyne.TextAlignLeading, fyne.TextStyle{Bold: true})

	// --- Appearance & Language Controls ---
	var (
		themeRadio         *widget.RadioGroup
		dynamicColorsCheck *widget.Check
		windowBlurCheck    *widget.Check
		transpSlider       *widget.Slider
		muteCheck          *widget.Check
		repeatRadio        *widget.RadioGroup
		shuffleCheck       *widget.Check
		showPlaylistCheck  *widget.Check
		resetSplitBtn      *widget.Button
		closeBtn           *widget.Button
	)

	themeLabelForMode := func(t Translations, mode ThemeMode) string {
		switch mode {
		case ThemeLight:
			return t.ThemeLight
		case ThemeDark:
			return t.ThemeDark
		default:
			return t.ThemeSystem
		}
	}

	repeatLabelForMode := func(t Translations, mode playlist.RepeatMode) string {
		switch mode {
		case playlist.RepeatAll:
			return t.RepeatAll
		case playlist.RepeatOne:
			return t.RepeatOne
		default:
			return t.RepeatOff
		}
	}

	refreshModalTexts := func() {
		t := m.tr()
		syncingUI = true
		defer func() { syncingUI = false }()

		titleLbl.SetText(t.SettingsTitle)
		generalHdr.SetText(t.GeneralSection)
		langLbl.SetText(t.LanguageLabel)
		themeLbl.SetText(t.ThemeLabel)
		transpLbl.SetText(t.TransparencyLabel)

		themeRadio.Options = []string{t.ThemeSystem, t.ThemeLight, t.ThemeDark}
		themeRadio.Selected = themeLabelForMode(t, m.melosTheme.Mode())
		themeRadio.Refresh()

		dynamicColorsCheck.Text = t.MatchCoverColorsCheck
		dynamicColorsCheck.Refresh()

		windowBlurCheck.Text = t.WindowBlurCheck
		windowBlurCheck.Refresh()

		playbackHdr.SetText(t.PlaybackSection)
		volLbl.SetText(t.VolumeLabel)
		muteCheck.Text = t.MuteAudioCheck
		muteCheck.Refresh()

		repeatLbl.SetText(t.RepeatLabel)
		repeatRadio.Options = []string{t.RepeatOff, t.RepeatAll, t.RepeatOne}
		repeatRadio.Selected = repeatLabelForMode(t, m.queue.Repeat())
		repeatRadio.Refresh()

		shuffleCheck.Text = t.ShuffleCheck
		shuffleCheck.Refresh()

		layoutHdr.SetText(t.LayoutSection)
		showPlaylistCheck.Text = t.ShowPlaylistCheck
		showPlaylistCheck.Refresh()

		resetSplitBtn.SetText(t.ResetColumnWidthBtn)
		closeBtn.SetText(t.Close)
	}

	langSelect := widget.NewSelect(LanguageOptions(), func(selected string) {
		if syncingUI {
			return
		}
		target := LanguageFromDisplayName(selected)
		if target != m.lang {
			m.setLanguage(target)
			refreshModalTexts()
		}
	})
	syncingUI = true
	langSelect.SetSelected(tr.LanguageName)
	syncingUI = false

	themeRadio = widget.NewRadioGroup([]string{tr.ThemeSystem, tr.ThemeLight, tr.ThemeDark}, func(selected string) {
		if syncingUI {
			return
		}
		t := m.tr()
		target := ThemeAuto
		switch selected {
		case t.ThemeLight:
			target = ThemeLight
		case t.ThemeDark:
			target = ThemeDark
		}
		if target != m.melosTheme.Mode() {
			m.setThemeMode(target, false)
		}
	})
	themeRadio.Horizontal = true
	syncingUI = true
	themeRadio.SetSelected(themeLabelForMode(tr, m.melosTheme.Mode()))
	syncingUI = false

	dynamicColorsCheck = widget.NewCheck(tr.MatchCoverColorsCheck, func(checked bool) {
		if syncingUI {
			return
		}
		if checked != m.melosTheme.DynamicColorsEnabled() {
			m.toggleDynamicColors()
		}
	})
	dynamicColorsCheck.Checked = m.melosTheme.DynamicColorsEnabled()

	curTransp := math.Round(m.windowTransparency)
	transpValueLbl := widget.NewLabel(fmt.Sprintf("%d%%", int(curTransp)))

	windowBlurCheck = widget.NewCheck(tr.WindowBlurCheck, func(checked bool) {
		if syncingUI {
			return
		}
		if checked != m.windowBlurEnabled {
			m.setWindowBlurEnabled(checked, false)
		}
		newPct := math.Round(m.windowTransparency)
		if transpSlider != nil && math.Abs(transpSlider.Value-newPct) > 0.4 {
			syncingUI = true
			transpSlider.SetValue(newPct)
			transpValueLbl.SetText(fmt.Sprintf("%d%%", int(newPct)))
			syncingUI = false
		}
	})
	windowBlurCheck.Checked = m.windowBlurEnabled

	transpSlider = widget.NewSlider(0, 50)
	transpSlider.Step = 1
	transpSlider.SetValue(curTransp)
	transpSlider.OnChanged = func(val float64) {
		if syncingUI {
			return
		}
		pct := math.Round(val)
		transpValueLbl.SetText(fmt.Sprintf("%d%%", int(pct)))
		if pct > 0 && !m.windowBlurEnabled {
			m.setWindowBlurEnabled(true, false)
			syncingUI = true
			windowBlurCheck.SetChecked(true)
			syncingUI = false
		}
		m.setWindowTransparency(pct)
	}

	// --- Playback Section ---
	curVol, curMuted := m.engine.Volume()
	volPct := math.Round(curVol * 100)
	volValueLbl := widget.NewLabel(fmt.Sprintf("%d%%", int(volPct)))
	volSlider := widget.NewSlider(0, 100)
	volSlider.Step = 1
	volSlider.SetValue(volPct)
	volSlider.OnChanged = func(val float64) {
		v := clamp01(val / 100.0)
		m.engine.SetVolume(v)
		m.fyneApp.Preferences().SetFloat(prefKeyVolume, v)
		volValueLbl.SetText(fmt.Sprintf("%d%%", int(math.Round(val))))
	}

	muteCheck = widget.NewCheck(tr.MuteAudioCheck, func(checked bool) {
		if syncingUI {
			return
		}
		_, muted := m.engine.Volume()
		if checked != muted {
			m.engine.ToggleMute()
		}
	})
	muteCheck.Checked = curMuted

	repeatRadio = widget.NewRadioGroup([]string{tr.RepeatOff, tr.RepeatAll, tr.RepeatOne}, func(selected string) {
		if syncingUI {
			return
		}
		t := m.tr()
		target := playlist.RepeatOff
		switch selected {
		case t.RepeatAll:
			target = playlist.RepeatAll
		case t.RepeatOne:
			target = playlist.RepeatOne
		}
		for m.queue.Repeat() != target {
			m.queue.CycleRepeat()
		}
		m.fyneApp.Preferences().SetInt(prefKeyRepeat, int(target))
		m.repeatBtn.SetIconGetter(m.repeatIconGetter(target))
	})
	repeatRadio.Horizontal = true
	syncingUI = true
	repeatRadio.SetSelected(repeatLabelForMode(tr, m.queue.Repeat()))
	syncingUI = false

	shuffleCheck = widget.NewCheck(tr.ShuffleCheck, func(checked bool) {
		if syncingUI {
			return
		}
		if checked != m.queue.Shuffle() {
			m.toggleShuffle()
		}
	})
	shuffleCheck.Checked = m.queue.Shuffle()

	// --- Layout Section ---
	showPlaylistCheck = widget.NewCheck(tr.ShowPlaylistCheck, func(checked bool) {
		if syncingUI {
			return
		}
		m.setSidebarVisible(checked)
	})
	showPlaylistCheck.Checked = m.splitLayout.showLeft

	resetSplitBtn = widget.NewButton(tr.ResetColumnWidthBtn, func() {
		m.splitLayout.ratio = defaultSplitRatio
		m.fyneApp.Preferences().SetFloat(prefKeySplitRatio, defaultSplitRatio)
		m.splitRoot.Refresh()
		m.showToast(m.tr().ToastColumnWidthReset)
	})

	content := container.NewVBox(
		generalHdr,
		container.NewBorder(nil, nil, langLbl, nil, langSelect),
		container.NewBorder(nil, nil, themeLbl, nil, themeRadio),
		dynamicColorsCheck,
		windowBlurCheck,
		container.NewBorder(nil, nil, transpLbl, transpValueLbl, transpSlider),
		widget.NewSeparator(),
		playbackHdr,
		container.NewBorder(nil, nil, volLbl, volValueLbl, volSlider),
		muteCheck,
		container.NewBorder(nil, nil, repeatLbl, nil, repeatRadio),
		shuffleCheck,
		widget.NewSeparator(),
		layoutHdr,
		showPlaylistCheck,
		container.NewHBox(resetSplitBtn),
	)

	scroll := container.NewVScroll(container.NewPadded(content))
	scroll.SetMinSize(fyne.NewSize(400, 420))

	closeBtn = widget.NewButton(tr.Close, func() {
		if m.settingsModal != nil {
			m.settingsModal.Hide()
			m.settingsModal = nil
		}
	})

	header := container.NewVBox(titleLbl, widget.NewSeparator())
	footer := container.NewVBox(widget.NewSeparator(), container.NewCenter(closeBtn))
	modalBody := container.NewBorder(header, footer, nil, nil, scroll)

	modal := widget.NewModalPopUp(container.NewPadded(modalBody), m.win.Canvas())
	modal.Resize(fyne.NewSize(455, 535))
	m.settingsModal = modal
	modal.Show()
}
