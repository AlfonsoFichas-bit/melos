package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/speaker"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

type player struct {
	ctrl     *beep.Ctrl
	streamer beep.StreamSeekCloser
	file     *os.File

	speakerInited bool
	speakerSR     beep.SampleRate

	fileLabel   *widget.Label
	statusLabel *widget.Label
	playBtn     *widget.Button
}

func (p *player) closeCurrent() {
	speaker.Clear()
	if p.streamer != nil {
		_ = p.streamer.Close()
		p.streamer = nil
	}
	if p.file != nil {
		_ = p.file.Close()
		p.file = nil
	}
	p.ctrl = nil
}

func (p *player) load(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}

	streamer, format, err := decodeByExt(f, path)
	if err != nil {
		_ = f.Close()
		return err
	}

	p.closeCurrent()
	p.file = f
	p.streamer = streamer

	// Inicializa el speaker una sola vez con una tasa de muestreo fija.
	// Los archivos con otra tasa se remuestrean.
	if !p.speakerInited {
		p.speakerSR = format.SampleRate
		speaker.Init(p.speakerSR, p.speakerSR.N(time.Second/10))
		p.speakerInited = true
	}

	var s beep.Streamer = streamer
	if format.SampleRate != p.speakerSR {
		s = beep.Resample(4, format.SampleRate, p.speakerSR, streamer)
	}

	p.ctrl = &beep.Ctrl{Streamer: s, Paused: false}
	speaker.Play(p.ctrl)

	p.fileLabel.SetText(filepath.Base(path))
	p.statusLabel.SetText("Reproduciendo")
	p.playBtn.SetText("Pausar")
	return nil
}

func decodeByExt(f *os.File, path string) (beep.StreamSeekCloser, beep.Format, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		return mp3.Decode(f)
	case ".wav":
		return wav.Decode(f)
	case ".flac":
		return flac.Decode(f)
	case ".ogg":
		return vorbis.Decode(f)
	default:
		return nil, beep.Format{}, fmt.Errorf("formato no soportado: %s (usa .mp3, .wav, .flac, .ogg)", filepath.Ext(path))
	}
}

func (p *player) togglePause() {
	if p.ctrl == nil {
		p.statusLabel.SetText("Abre un archivo para reproducir")
		return
	}
	speaker.Lock()
	p.ctrl.Paused = !p.ctrl.Paused
	paused := p.ctrl.Paused
	speaker.Unlock()

	if paused {
		p.statusLabel.SetText("Pausado")
		p.playBtn.SetText("Reproducir")
	} else {
		p.statusLabel.SetText("Reproduciendo")
		p.playBtn.SetText("Pausar")
	}
}

func (p *player) stop() {
	if p.ctrl == nil {
		p.statusLabel.SetText("Detenido")
		return
	}
	speaker.Lock()
	if p.streamer != nil {
		_ = p.streamer.Seek(0)
	}
	p.ctrl.Paused = true
	speaker.Unlock()
	p.statusLabel.SetText("Detenido")
	p.playBtn.SetText("Reproducir")
}

func main() {
	a := app.New()
	w := a.NewWindow("Melos")
	w.Resize(fyne.NewSize(480, 220))

	p := &player{
		fileLabel:   widget.NewLabel("Ningún archivo seleccionado"),
		statusLabel: widget.NewLabel("Listo"),
	}

	openBtn := widget.NewButton("Abrir archivo", func() {
		fd := dialog.NewFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				dialog.ShowError(err, w)
				return
			}
			if reader == nil {
				return // usuario canceló
			}
			path := reader.URI().Path()
			_ = reader.Close()

			if err := p.load(path); err != nil {
				dialog.ShowError(err, w)
				return
			}
		}, w)
		fd.Show()
	})

	p.playBtn = widget.NewButton("Reproducir", func() {
		p.togglePause()
	})

	stopBtn := widget.NewButton("Detener", func() {
		p.stop()
	})

	controls := container.NewHBox(openBtn, p.playBtn, stopBtn)
	content := container.NewVBox(
		widget.NewLabelWithStyle("Reproductor simple", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("Archivo:"),
		p.fileLabel,
		controls,
		widget.NewLabel("Estado:"),
		p.statusLabel,
	)

	w.SetContent(container.NewPadded(content))
	w.SetOnClosed(func() {
		p.closeCurrent()
	})
	w.ShowAndRun()
}
