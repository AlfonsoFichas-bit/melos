package audio

import (
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/speaker"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

const defaultSpeakerSampleRate = beep.SampleRate(44100)

// Engine manages audio decoding, playback, seeking, and volume control via beep.
type Engine struct {
	mu sync.Mutex

	speakerInited bool
	speakerSR     beep.SampleRate

	file         *os.File
	streamer     beep.StreamSeekCloser
	format       beep.Format
	ctrl         *beep.Ctrl
	volumeCtrl   *effects.Volume
	cancelStream context.CancelFunc

	volume float64 // linear 0.0 to 1.0
	muted  bool

	// Lock-free playback & 3-band audio state for 60 FPS UI visualizer
	playingAtomic  atomic.Bool
	bandLowBits    atomic.Uint64
	bandMidBits    atomic.Uint64
	bandHighBits   atomic.Uint64
	lastSampleNano atomic.Int64

	gen          uint64
	onTrackEnded func()
}

// NewEngine creates a new audio playback engine.
func NewEngine() *Engine {
	return &Engine{
		volume: 1.0,
	}
}

// SetOnTrackEnded registers a callback invoked asynchronously when a track finishes naturally.
func (e *Engine) SetOnTrackEnded(fn func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.onTrackEnded = fn
}

// DecodeByExt decodes an audio file based on its extension.
func DecodeByExt(f *os.File, path string) (beep.StreamSeekCloser, beep.Format, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3":
		return mp3.Decode(f)
	case ".wav":
		return wav.Decode(f)
	case ".flac":
		return flac.Decode(f)
	case ".ogg":
		return vorbis.Decode(f)
	case ".m4a":
		return DecodeM4A(f, nil, 0)
	default:
		return nil, beep.Format{}, fmt.Errorf("unsupported audio format: %s (supported: .mp3, .wav, .flac, .ogg, .m4a)", filepath.Ext(path))
	}
}

// LoadAndPlay opens, decodes, and immediately starts playing the given local audio file.
func (e *Engine) LoadAndPlay(path string) (time.Duration, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}

	streamer, format, err := DecodeByExt(f, path)
	if err != nil {
		_ = f.Close()
		return 0, err
	}

	return e.startPlayback(f, streamer, format, nil)
}

// StreamCodec identifies the container/codec for an online audio stream.
type StreamCodec int

const (
	StreamCodecWebMOpus StreamCodec = iota
	StreamCodecM4A
)

// DecodedStream encapsulates a decoded beep stream and format so callers outside package audio
// do not need to import beep directly.
type DecodedStream struct {
	streamer beep.StreamSeekCloser
	format   beep.Format
}

// Close releases the underlying decoded stream if it has not been handed off to Engine.
func (d *DecodedStream) Close() error {
	if d == nil || d.streamer == nil {
		return nil
	}
	err := d.streamer.Close()
	d.streamer = nil
	return err
}

// DecodeStream decodes a seekable WebM/Opus or M4A stream in pure Go.
func DecodeStream(codec StreamCodec, r io.ReadSeeker, closer io.Closer, fallbackDuration time.Duration) (*DecodedStream, error) {
	var (
		streamer beep.StreamSeekCloser
		format   beep.Format
		err      error
	)
	switch codec {
	case StreamCodecWebMOpus:
		streamer, format, err = DecodeWebMOpus(r, closer, fallbackDuration)
	case StreamCodecM4A:
		streamer, format, err = DecodeM4A(r, closer, fallbackDuration)
	default:
		return nil, fmt.Errorf("unsupported stream codec: %d", codec)
	}
	if err != nil {
		return nil, err
	}
	return &DecodedStream{
		streamer: streamer,
		format:   format,
	}, nil
}

// LoadAndPlayDecoded starts playing a DecodedStream created by DecodeStream.
// Engine takes ownership of closing ds and invoking cancel when playback stops.
func (e *Engine) LoadAndPlayDecoded(ds *DecodedStream, cancel context.CancelFunc) (time.Duration, error) {
	if ds == nil || ds.streamer == nil {
		return 0, fmt.Errorf("decoded audio stream is nil")
	}
	s := ds.streamer
	f := ds.format
	ds.streamer = nil
	return e.startPlayback(nil, s, f, cancel)
}

// LoadAndPlayStreamer starts playing an already decoded beep.StreamSeekCloser (such as a YouTube stream).
// If cancel is non-nil, it is invoked prior to closing the stream so blocked reads unblock cleanly.
func (e *Engine) LoadAndPlayStreamer(streamer beep.StreamSeekCloser, format beep.Format, cancel context.CancelFunc) (time.Duration, error) {
	if streamer == nil {
		return 0, fmt.Errorf("audio streamer is nil")
	}
	return e.startPlayback(nil, streamer, format, cancel)
}

func (e *Engine) startPlayback(f *os.File, streamer beep.StreamSeekCloser, format beep.Format, cancel context.CancelFunc) (time.Duration, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.speakerInited {
		e.speakerSR = defaultSpeakerSampleRate
		if err := speaker.Init(e.speakerSR, e.speakerSR.N(time.Second/15)); err != nil {
			if cancel != nil {
				cancel()
			}
			_ = streamer.Close()
			if f != nil {
				_ = f.Close()
			}
			return 0, fmt.Errorf("failed to initialize audio device: %w", err)
		}
		e.speakerInited = true
	}

	e.closeCurrentLocked()
	e.gen++
	currentGen := e.gen

	e.file = f
	e.streamer = streamer
	e.format = format
	e.cancelStream = cancel

	var s beep.Streamer = streamer
	if format.SampleRate != e.speakerSR {
		s = beep.Resample(4, format.SampleRate, e.speakerSR, streamer)
	}
	s = &levelMeterStreamer{
		inner:  s,
		engine: e,
	}

	volGain, silent := linearToVolume(e.volume, e.muted)
	e.volumeCtrl = &effects.Volume{
		Streamer: s,
		Base:     2,
		Volume:   volGain,
		Silent:   silent,
	}
	e.ctrl = &beep.Ctrl{
		Streamer: e.volumeCtrl,
		Paused:   false,
	}
	e.playingAtomic.Store(true)

	seq := beep.Seq(e.ctrl, beep.Callback(func() {
		go e.handleTrackFinished(currentGen)
	}))
	speaker.Play(seq)

	return e.durationLocked(), nil
}

func (e *Engine) handleTrackFinished(gen uint64) {
	e.mu.Lock()
	if e.gen != gen {
		e.mu.Unlock()
		return
	}
	e.playingAtomic.Store(false)
	e.resetBands()
	cb := e.onTrackEnded
	e.mu.Unlock()

	if cb != nil {
		cb()
	}
}

// Close releases the current audio stream and clears the speaker.
func (e *Engine) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.gen++
	e.closeCurrentLocked()
}

func (e *Engine) closeCurrentLocked() {
	// Cancel any remote network stream FIRST so blocked reads exit before speaker.Clear acquires speaker.Lock.
	if e.cancelStream != nil {
		e.cancelStream()
		e.cancelStream = nil
	}
	if e.speakerInited {
		speaker.Clear()
	}
	if e.streamer != nil {
		_ = e.streamer.Close()
		e.streamer = nil
	}
	if e.file != nil {
		_ = e.file.Close()
		e.file = nil
	}
	e.ctrl = nil
	e.volumeCtrl = nil
	e.format = beep.Format{}
	e.playingAtomic.Store(false)
	e.resetBands()
}

// TogglePlayPause toggles between playing and paused. Returns the new playing state.
func (e *Engine) TogglePlayPause() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.ctrl == nil {
		e.playingAtomic.Store(false)
		return false
	}
	speaker.Lock()
	e.ctrl.Paused = !e.ctrl.Paused
	playing := !e.ctrl.Paused
	speaker.Unlock()
	e.playingAtomic.Store(playing)
	if !playing {
		e.resetBands()
	}
	return playing
}

// SetPaused explicitly pauses or resumes playback.
func (e *Engine) SetPaused(paused bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.ctrl == nil {
		e.playingAtomic.Store(false)
		return
	}
	speaker.Lock()
	e.ctrl.Paused = paused
	speaker.Unlock()
	e.playingAtomic.Store(!paused)
	if paused {
		e.resetBands()
	}
}

// IsPlaying reports whether a track is currently loaded and actively playing (lock-free).
func (e *Engine) IsPlaying() bool {
	return e.playingAtomic.Load()
}

// HasTrack reports whether an audio stream is currently loaded.
func (e *Engine) HasTrack() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.streamer != nil && e.ctrl != nil
}

// Position returns the current playback position.
func (e *Engine) Position() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.streamer == nil || e.format.SampleRate <= 0 {
		return 0
	}
	speaker.Lock()
	pos := e.streamer.Position()
	speaker.Unlock()
	if pos < 0 {
		pos = 0
	}
	return e.format.SampleRate.D(pos)
}

// Duration returns the total duration of the loaded track.
func (e *Engine) Duration() time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.durationLocked()
}

func (e *Engine) durationLocked() time.Duration {
	if e.streamer == nil || e.format.SampleRate <= 0 {
		return 0
	}
	length := e.streamer.Len()
	if length <= 0 {
		return 0
	}
	return e.format.SampleRate.D(length)
}

// SeekFraction seeks to a normalized position in [0.0, 1.0].
func (e *Engine) SeekFraction(fraction float64) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.streamer == nil {
		return nil
	}
	if fraction < 0 {
		fraction = 0
	}
	if fraction > 1 {
		fraction = 1
	}

	length := e.streamer.Len()
	if length <= 0 {
		return nil
	}

	target := int(math.Round(fraction * float64(length-1)))
	if target < 0 {
		target = 0
	}
	if target >= length {
		target = length - 1
	}

	speaker.Lock()
	err := e.streamer.Seek(target)
	speaker.Unlock()
	return err
}

// SeekBy shifts the current playback position by delta.
func (e *Engine) SeekBy(delta time.Duration) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.streamer == nil || e.format.SampleRate <= 0 {
		return nil
	}
	length := e.streamer.Len()
	if length <= 0 {
		return nil
	}

	speaker.Lock()
	cur := e.streamer.Position()
	target := cur + e.format.SampleRate.N(delta)
	if target < 0 {
		target = 0
	}
	if target >= length {
		target = length - 1
	}
	err := e.streamer.Seek(target)
	speaker.Unlock()
	return err
}

// Volume returns the current linear volume in [0.0, 1.0] and mute state.
func (e *Engine) Volume() (float64, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.volume, e.muted
}

// SetVolume updates the linear volume in [0.0, 1.0].
func (e *Engine) SetVolume(v float64) {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	e.volume = v
	if v > 0 {
		e.muted = false
	}
	e.applyVolumeLocked()
}

// ToggleMute toggles audio mute state and returns the new muted status.
func (e *Engine) ToggleMute() bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.muted = !e.muted
	e.applyVolumeLocked()
	return e.muted
}

func (e *Engine) applyVolumeLocked() {
	if e.volumeCtrl == nil {
		return
	}
	gain, silent := linearToVolume(e.volume, e.muted)
	speaker.Lock()
	e.volumeCtrl.Volume = gain
	e.volumeCtrl.Silent = silent
	speaker.Unlock()
}

func linearToVolume(linear float64, muted bool) (float64, bool) {
	if muted || linear <= 0.001 {
		return -10, true
	}
	if linear >= 0.999 {
		return 0, false
	}
	// Smooth perceptual gain curve (Base 2: -5 is ~1/32 amplitude, 0 is unity).
	return math.Log2(linear) * 1.4, false
}

func (e *Engine) resetBands() {
	e.bandLowBits.Store(0)
	e.bandMidBits.Store(0)
	e.bandHighBits.Store(0)
	e.lastSampleNano.Store(0)
}

// AudioBands returns lock-free normalized [0..1] energy for Low, Mid, and High frequency bands.
func (e *Engine) AudioBands() (low, mid, high float64) {
	last := e.lastSampleNano.Load()
	if last == 0 || time.Now().UnixNano()-last > int64(140*time.Millisecond) {
		return 0, 0, 0
	}
	low = math.Float64frombits(e.bandLowBits.Load())
	mid = math.Float64frombits(e.bandMidBits.Load())
	high = math.Float64frombits(e.bandHighBits.Load())
	return low, mid, high
}

// levelMeterStreamer taps the audio stream with two lightweight one-pole IIR filters
// to extract bass, mid, and treble RMS energy without allocations or lock contention.
type levelMeterStreamer struct {
	inner  beep.Streamer
	engine *Engine
	lp1    float64
	lp2    float64
}

func (m *levelMeterStreamer) Stream(samples [][2]float64) (n int, ok bool) {
	n, ok = m.inner.Stream(samples)
	if n <= 0 {
		m.engine.resetBands()
		return n, ok
	}

	const alphaLow = 0.038 // ~270 Hz cutoff at 44.1 kHz
	const alphaMid = 0.28  // ~2.4 kHz cutoff at 44.1 kHz

	lp1 := m.lp1
	lp2 := m.lp2
	var sumLow, sumMid, sumHigh float64

	for i := 0; i < n; i++ {
		mono := (samples[i][0] + samples[i][1]) * 0.5
		lp1 += alphaLow * (mono - lp1)
		lp2 += alphaMid * (mono - lp2)

		low := lp1
		mid := lp2 - lp1
		high := mono - lp2

		sumLow += low * low
		sumMid += mid * mid
		sumHigh += high * high
	}
	m.lp1 = lp1
	m.lp2 = lp2

	invN := 1.0 / float64(n)
	rmsLow := math.Sqrt(sumLow * invN)
	rmsMid := math.Sqrt(sumMid * invN)
	rmsHigh := math.Sqrt(sumHigh * invN)

	// Perceptual soft-knee compression to [0, 1]
	bLow := 1.0 - math.Exp(-rmsLow*5.8)
	bMid := 1.0 - math.Exp(-rmsMid*9.2)
	bHigh := 1.0 - math.Exp(-rmsHigh*14.5)

	m.engine.bandLowBits.Store(math.Float64bits(bLow))
	m.engine.bandMidBits.Store(math.Float64bits(bMid))
	m.engine.bandHighBits.Store(math.Float64bits(bHigh))
	m.engine.lastSampleNano.Store(time.Now().UnixNano())

	return n, ok
}

func (m *levelMeterStreamer) Err() error {
	return m.inner.Err()
}
