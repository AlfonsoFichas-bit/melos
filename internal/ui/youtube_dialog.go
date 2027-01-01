package ui

import (
	"context"
	"errors"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"melos/internal/youtube"
)

// showYouTubeDialog opens a compact modal where the user can paste a YouTube or YouTube Music
// song or playlist URL and add it directly to the Melos playback queue.
func (m *App) showYouTubeDialog() {
	m.closeYouTubeDialog()

	tr := m.tr()
	var (
		resolveCancel context.CancelFunc
		resolving     bool
	)

	titleLbl := widget.NewLabelWithStyle(tr.YouTubeModalTitle, fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	hintLbl := widget.NewLabel(tr.YouTubeURLHint)
	hintLbl.Wrapping = fyne.TextWrapWord

	urlEntry := widget.NewEntry()
	urlEntry.SetPlaceHolder(tr.YouTubeURLPlaceholder)

	progress := widget.NewProgressBarInfinite()
	progress.Stop()
	progress.Hide()

	statusLbl := widget.NewLabel("")
	statusLbl.Wrapping = fyne.TextWrapWord
	statusLbl.Hide()

	var addBtn *widget.Button
	var cancelBtn *widget.Button

	closeModal := func() {
		if resolveCancel != nil {
			resolveCancel()
			resolveCancel = nil
		}
		if m.ytModal != nil {
			m.ytModal.Hide()
			m.ytModal = nil
			m.ytModalCancel = nil
		}
	}

	submit := func() {
		if resolving {
			return
		}
		raw := strings.TrimSpace(urlEntry.Text)
		if _, err := youtube.ParseURL(raw); err != nil {
			statusLbl.SetText(m.tr().YouTubeInvalidURL)
			statusLbl.Show()
			return
		}

		resolving = true
		urlEntry.Disable()
		addBtn.Disable()
		statusLbl.SetText(m.tr().YouTubeResolving)
		statusLbl.Show()
		progress.Show()
		progress.Start()

		ctx, cancel := context.WithCancel(context.Background())
		resolveCancel = cancel

		go func() {
			tracks, startVideoID, err := m.yt.ResolveURL(ctx, raw)
			fyne.Do(func() {
				resolving = false
				resolveCancel = nil
				progress.Stop()
				progress.Hide()

				if ctx.Err() != nil || errors.Is(err, context.Canceled) {
					return
				}
				if err != nil {
					urlEntry.Enable()
					addBtn.Enable()
					statusLbl.SetText(err.Error())
					statusLbl.Show()
					return
				}

				closeModal()
				m.addYouTubeTracks(tracks, startVideoID)
			})
		}()
	}

	urlEntry.OnSubmitted = func(_ string) {
		submit()
	}

	cancelBtn = widget.NewButton(tr.Cancel, func() {
		closeModal()
	})
	addBtn = widget.NewButton(tr.Add, func() {
		submit()
	})
	addBtn.Importance = widget.HighImportance

	formBody := container.NewVBox(
		hintLbl,
		urlEntry,
		progress,
		statusLbl,
	)

	header := container.NewVBox(titleLbl, widget.NewSeparator())
	footer := container.NewVBox(
		widget.NewSeparator(),
		container.NewHBox(
			layout.NewSpacer(),
			cancelBtn,
			addBtn,
		),
	)
	modalBody := container.NewBorder(header, footer, nil, nil, container.NewPadded(formBody))

	modal := widget.NewModalPopUp(container.NewPadded(modalBody), m.win.Canvas())
	modalW := float32(470)
	if winW := m.win.Canvas().Size().Width; winW > 0 && winW-36 < modalW {
		modalW = winW - 36
		if modalW < 300 {
			modalW = 300
		}
	}
	modal.Resize(fyne.NewSize(modalW, 240))
	m.ytModal = modal
	m.ytModalCancel = closeModal
	modal.Show()

	if c := m.win.Canvas(); c != nil {
		c.Focus(urlEntry)
	}
}

func (m *App) closeYouTubeDialog() {
	if m.ytModalCancel != nil {
		cancel := m.ytModalCancel
		m.ytModalCancel = nil
		cancel()
	}
	if m.ytModal != nil {
		m.ytModal.Hide()
		m.ytModal = nil
	}
}
