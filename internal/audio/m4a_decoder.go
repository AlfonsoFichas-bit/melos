package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/gopxl/beep/v2"
	m4a "github.com/tphakala/go-m4a"
	"github.com/tphakala/go-m4a/aacm4a"
	"github.com/tphakala/go-opus/opus"
)

const m4aMaxBoxBuffer = 8 << 20 // 8 MiB max metadata box buffer

// DecodeM4A decodes a local or remote M4A/MP4 audio stream (AAC-LC or Opus)
// in pure Go without cgo or external binaries, returning a beep.StreamSeekCloser.
func DecodeM4A(r io.ReadSeeker, closer io.Closer, fallbackDuration time.Duration) (beep.StreamSeekCloser, beep.Format, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, beep.Format{}, fmt.Errorf("m4a seek start: %w", err)
	}

	rd, err := m4a.NewReader(r, m4a.WithMaxBoxBuffer(m4aMaxBoxBuffer))
	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("m4a parse: %w", err)
	}
	info := rd.Info()

	switch info.Codec {
	case m4a.CodecAACLC:
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			return nil, beep.Format{}, fmt.Errorf("m4a rewind: %w", err)
		}
		dec, decInfo, err := aacm4a.NewSeekableDecoder(r, m4a.WithMaxBoxBuffer(m4aMaxBoxBuffer))
		if err != nil {
			return nil, beep.Format{}, fmt.Errorf("m4a aac decoder: %w", err)
		}
		return newM4AAACStreamer(dec, decInfo, closer, fallbackDuration)

	case m4a.CodecOpus:
		return newM4AOpusStreamer(rd, info, closer, fallbackDuration)

	default:
		return nil, beep.Format{}, fmt.Errorf("unsupported m4a audio codec: %v", info.Codec)
	}
}

// --- AAC-LC in M4A streamer ---

type m4aAACStreamer struct {
	dec      *aacm4a.Decoder
	closer   io.Closer
	channels int
	sr       beep.SampleRate
	dur      time.Duration
	total    int
	pos      int

	byteBuf []byte
	rem     [4]byte
	remLen  int
	eof     bool
	err     error
}

func newM4AAACStreamer(dec *aacm4a.Decoder, info m4a.Info, closer io.Closer, fallbackDuration time.Duration) (beep.StreamSeekCloser, beep.Format, error) {
	sr := info.SampleRate
	if sr <= 0 {
		sr = 44100
	}
	ch := info.Channels
	if ch != 1 {
		ch = 2
	}

	dur := info.Duration
	if dur <= 0 {
		dur = fallbackDuration
	}
	sampleRate := beep.SampleRate(sr)
	total := 0
	if dur > 0 {
		total = sampleRate.N(dur)
	} else if info.FrameCount > 0 {
		total = info.FrameCount * 1024
		dur = sampleRate.D(total)
	}

	s := &m4aAACStreamer{
		dec:      dec,
		closer:   closer,
		channels: ch,
		sr:       sampleRate,
		dur:      dur,
		total:    total,
		byteBuf:  make([]byte, 8192),
	}
	format := beep.Format{
		SampleRate:  sampleRate,
		NumChannels: 2,
		Precision:   2,
	}
	return s, format, nil
}

func (s *m4aAACStreamer) Stream(samples [][2]float64) (int, bool) {
	if s.err != nil || s.eof {
		return 0, false
	}

	bytesPerFrame := s.channels * 2
	filled := 0

	for filled < len(samples) {
		needBytes := (len(samples)-filled)*bytesPerFrame - s.remLen
		if needBytes < 1 {
			needBytes = 1
		}
		if maxRead := len(s.byteBuf) - s.remLen; needBytes > maxRead {
			needBytes = maxRead
		}

		copy(s.byteBuf, s.rem[:s.remLen])
		n, rerr := s.dec.Read(s.byteBuf[s.remLen : s.remLen+needBytes])
		totalBytes := s.remLen + n
		frames := totalBytes / bytesPerFrame
		leftover := totalBytes % bytesPerFrame

		for i := 0; i < frames; i++ {
			off := i * bytesPerFrame
			if s.channels == 1 {
				v := float64(int16(binary.LittleEndian.Uint16(s.byteBuf[off:off+2]))) / 32768.0
				samples[filled][0] = v
				samples[filled][1] = v
			} else {
				l := float64(int16(binary.LittleEndian.Uint16(s.byteBuf[off:off+2]))) / 32768.0
				r := float64(int16(binary.LittleEndian.Uint16(s.byteBuf[off+2:off+4]))) / 32768.0
				samples[filled][0] = l
				samples[filled][1] = r
			}
			filled++
			s.pos++
		}

		if leftover > 0 {
			copy(s.rem[:leftover], s.byteBuf[frames*bytesPerFrame:totalBytes])
		}
		s.remLen = leftover

		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				s.eof = true
			} else {
				s.err = rerr
			}
			break
		}
		if n == 0 {
			break
		}
	}

	if filled > 0 {
		if s.pos > s.total {
			s.total = s.pos
		}
		return filled, true
	}
	return 0, false
}

func (s *m4aAACStreamer) Err() error    { return s.err }
func (s *m4aAACStreamer) Len() int      { return s.total }
func (s *m4aAACStreamer) Position() int { return s.pos }

func (s *m4aAACStreamer) Seek(p int) error {
	if p < 0 {
		p = 0
	}
	if s.total > 0 && p >= s.total {
		p = s.total - 1
		if p < 0 {
			p = 0
		}
	}

	targetDur := s.sr.D(p)
	if s.dur > 10*time.Millisecond && targetDur >= s.dur {
		targetDur = s.dur - 5*time.Millisecond
	}

	if err := s.dec.SeekTime(targetDur); err != nil {
		// Retry slightly earlier if target landed on trailing padding boundary.
		if targetDur > 50*time.Millisecond {
			if err2 := s.dec.SeekTime(targetDur - 50*time.Millisecond); err2 == nil {
				s.remLen = 0
				s.eof = false
				s.err = nil
				s.pos = s.sr.N(targetDur - 50*time.Millisecond)
				return nil
			}
		}
		return err
	}

	s.remLen = 0
	s.eof = false
	s.err = nil
	s.pos = p
	return nil
}

func (s *m4aAACStreamer) Close() error {
	if s.closer != nil {
		return s.closer.Close()
	}
	return nil
}

// --- Opus in M4A streamer ---

type m4aOpusStreamer struct {
	rd         *m4a.Reader
	dec        *opus.Decoder
	closer     io.Closer
	channels   int
	sr         beep.SampleRate
	dur        time.Duration
	total      int
	pos        int
	preSkip    int
	skipSample int

	pcmScratch []int16
	pcmPending []int16
	eof        bool
	err        error
}

func newM4AOpusStreamer(rd *m4a.Reader, info m4a.Info, closer io.Closer, fallbackDuration time.Duration) (beep.StreamSeekCloser, beep.Format, error) {
	ch := info.Channels
	if ch != 1 {
		ch = 2
	}
	dec, err := opus.NewDecoder(opusSampleRate, ch)
	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("m4a opus decoder: %w", err)
	}

	sr := beep.SampleRate(opusSampleRate)
	dur := info.Duration
	if dur <= 0 {
		dur = fallbackDuration
	}
	total := 0
	if dur > 0 {
		total = sr.N(dur)
	}
	preSkip := int(info.EncoderDelay)
	if preSkip < 0 {
		preSkip = 0
	}

	s := &m4aOpusStreamer{
		rd:         rd,
		dec:        dec,
		closer:     closer,
		channels:   ch,
		sr:         sr,
		dur:        dur,
		total:      total,
		preSkip:    preSkip,
		skipSample: preSkip,
		pcmScratch: make([]int16, opusMaxFrameSamples*ch),
	}
	format := beep.Format{
		SampleRate:  sr,
		NumChannels: 2,
		Precision:   2,
	}
	return s, format, nil
}

func (s *m4aOpusStreamer) Stream(samples [][2]float64) (int, bool) {
	if s.err != nil || s.eof {
		return 0, false
	}

	filled := 0
	for filled < len(samples) {
		if len(s.pcmPending) == 0 {
			au, err := s.rd.ReadFrame()
			if err != nil {
				if errors.Is(err, io.EOF) {
					s.eof = true
				} else {
					s.err = err
				}
				break
			}
			n, derr := s.dec.Decode(au, s.pcmScratch)
			if derr != nil || n <= 0 {
				continue
			}
			if s.skipSample > 0 {
				if s.skipSample >= n {
					s.skipSample -= n
					continue
				}
				start := s.skipSample * s.channels
				s.skipSample = 0
				s.pcmPending = s.pcmScratch[start : n*s.channels]
			} else {
				s.pcmPending = s.pcmScratch[:n*s.channels]
			}
		}

		if s.channels == 1 {
			avail := len(s.pcmPending)
			need := len(samples) - filled
			if avail > need {
				avail = need
			}
			for i := 0; i < avail; i++ {
				v := float64(s.pcmPending[i]) / 32768.0
				samples[filled+i][0] = v
				samples[filled+i][1] = v
			}
			s.pcmPending = s.pcmPending[avail:]
			filled += avail
			s.pos += avail
		} else {
			avail := len(s.pcmPending) / 2
			need := len(samples) - filled
			if avail > need {
				avail = need
			}
			for i := 0; i < avail; i++ {
				samples[filled+i][0] = float64(s.pcmPending[2*i]) / 32768.0
				samples[filled+i][1] = float64(s.pcmPending[2*i+1]) / 32768.0
			}
			s.pcmPending = s.pcmPending[avail*2:]
			filled += avail
			s.pos += avail
		}
	}

	if filled > 0 {
		if s.pos > s.total {
			s.total = s.pos
		}
		return filled, true
	}
	return 0, false
}

func (s *m4aOpusStreamer) Err() error    { return s.err }
func (s *m4aOpusStreamer) Len() int      { return s.total }
func (s *m4aOpusStreamer) Position() int { return s.pos }

func (s *m4aOpusStreamer) Seek(p int) error {
	if p < 0 {
		p = 0
	}
	if s.total > 0 && p >= s.total {
		p = s.total - 1
		if p < 0 {
			p = 0
		}
	}
	targetDur := s.sr.D(p)
	if s.dur > 10*time.Millisecond && targetDur >= s.dur {
		targetDur = s.dur - 5*time.Millisecond
	}
	sampleIdx, skip, err := s.rd.SeekTime(targetDur)
	if err != nil {
		if targetDur > 50*time.Millisecond {
			targetDur -= 50 * time.Millisecond
			sampleIdx, skip, err = s.rd.SeekTime(targetDur)
			if err == nil {
				p = s.sr.N(targetDur)
			}
		}
		if err != nil {
			return err
		}
	}
	// Back up up to 4 frames (~80 ms) for Opus pre-roll convergence.
	preRollFrames := 4
	startIdx := sampleIdx - preRollFrames
	if startIdx < 0 {
		preRollFrames += startIdx
		startIdx = 0
	}
	if err := s.rd.SeekSample(startIdx); err != nil {
		return err
	}
	s.dec.Reset()
	s.pcmPending = nil
	s.eof = false
	s.err = nil

	// Decode and discard pre-roll frames.
	for i := 0; i < preRollFrames; i++ {
		au, rerr := s.rd.ReadFrame()
		if rerr != nil {
			break
		}
		_, _ = s.dec.Decode(au, s.pcmScratch)
	}
	s.skipSample = int(skip)
	if s.skipSample < 0 {
		s.skipSample = 0
	}
	s.pos = p
	return nil
}

func (s *m4aOpusStreamer) Close() error {
	if s.closer != nil {
		return s.closer.Close()
	}
	return nil
}
