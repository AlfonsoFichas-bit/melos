package audio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/gopxl/beep/v2"
	"github.com/tphakala/go-opus/opus"
)

const (
	opusSampleRate      = 48000
	opusMaxFrameSamples = 5760 // 120 ms at 48 kHz
	opusSeekPreRoll     = 3840 // 80 ms pre-roll per RFC 6716

	// EBML / WebM element IDs
	ebmlIDHeader         = 0x1A45DFA3
	ebmlIDSegment        = 0x18538067
	ebmlIDSeekHead       = 0x114D9B74
	ebmlIDInfo           = 0x1549A966
	ebmlIDTimestampScale = 0x2AD7B1
	ebmlIDDuration       = 0x4489
	ebmlIDTracks         = 0x1654AE6B
	ebmlIDTrackEntry     = 0xAE
	ebmlIDTrackNumber    = 0xD7
	ebmlIDTrackType      = 0x83
	ebmlIDCodecID        = 0x86
	ebmlIDCodecDelay     = 0x56AA
	ebmlIDAudio          = 0xE1
	ebmlIDChannels       = 0x9F
	ebmlIDCluster        = 0x1F43B675
	ebmlIDClusterTime    = 0xE7
	ebmlIDSimpleBlock    = 0xA3
	ebmlIDBlockGroup     = 0xA0
	ebmlIDBlock          = 0xA1
	ebmlIDCues           = 0x1C53BB6B
	ebmlIDTags           = 0x1254C367
	ebmlIDAttachments    = 0x1941A469
	ebmlIDChapters       = 0x1043A770
	ebmlIDVoid           = 0xEC
	ebmlIDCRC32          = 0xBF
	ebmlIDBlockAdditions = 0x75A1
	ebmlIDBlockDuration  = 0x9B
	ebmlIDReferenceBlock = 0xFB
	ebmlIDDiscardPadding = 0x75A2
	ebmlIDPosition       = 0xA7
	ebmlIDPrevSize       = 0xAB
)

type webmClusterPoint struct {
	offset    int64
	samplePos int
}

type webmOpusStreamer struct {
	r      io.ReadSeeker
	closer io.Closer
	dec    *opus.Decoder

	channels        int
	audioTrackNum   uint64
	timestampScale  uint64 // nanoseconds per tick (default 1_000_000)
	preSkipSamples  int
	totalSamples    int
	firstClusterOff int64

	curOff      int64
	clusterTime uint64
	clusters    []webmClusterPoint
	packetQueue [][]byte

	pcmScratch  []int16
	pcmPending  []int16 // interleaved int16 samples ready to emit
	skipSamples int     // samples per channel to discard (pre-skip or seek trim)
	pos         int     // emitted sample index at 48 kHz
	eof         bool
	err         error
}

// DecodeWebMOpus opens a WebM/Matroska Opus audio stream in pure Go and returns a beep.StreamSeekCloser.
// Because EBML Clusters are streamed sequentially, playback begins as soon as headers and the first cluster arrive.
func DecodeWebMOpus(r io.ReadSeeker, closer io.Closer, fallbackDuration time.Duration) (beep.StreamSeekCloser, beep.Format, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, beep.Format{}, fmt.Errorf("webm seek start: %w", err)
	}

	s := &webmOpusStreamer{
		r:               r,
		closer:          closer,
		channels:        2,
		timestampScale:  1_000_000,
		firstClusterOff: -1,
	}

	if err := s.parseHeaders(fallbackDuration); err != nil {
		return nil, beep.Format{}, err
	}

	dec, err := opus.NewDecoder(opusSampleRate, s.channels)
	if err != nil {
		return nil, beep.Format{}, fmt.Errorf("init opus decoder: %w", err)
	}
	s.dec = dec
	s.pcmScratch = make([]int16, opusMaxFrameSamples*s.channels)
	s.skipSamples = s.preSkipSamples

	format := beep.Format{
		SampleRate:  beep.SampleRate(opusSampleRate),
		NumChannels: 2, // emitted as stereo [2]float64
		Precision:   2,
	}
	return s, format, nil
}

func (s *webmOpusStreamer) parseHeaders(fallbackDuration time.Duration) error {
	var durationTicks float64
	foundOpus := false

	for {
		elemStart := s.curOff
		id, size, unknown, err := s.readElementHeader()
		if err != nil {
			return fmt.Errorf("read webm header: %w", err)
		}

		switch id {
		case ebmlIDHeader:
			if err := s.skipBytes(size, unknown); err != nil {
				return fmt.Errorf("skip ebml header: %w", err)
			}
		case ebmlIDSegment:
			// Descend into Segment children (whether size is known or unknown).
			continue
		case ebmlIDInfo:
			if unknown {
				continue
			}
			endOff := s.curOff + int64(size)
			if err := s.parseInfo(endOff, &durationTicks); err != nil {
				return err
			}
		case ebmlIDTracks:
			if unknown {
				continue
			}
			endOff := s.curOff + int64(size)
			ok, err := s.parseTracks(endOff)
			if err != nil {
				return err
			}
			if ok {
				foundOpus = true
			}
		case ebmlIDCluster:
			// First cluster reached! Rewind to cluster start so Stream() reads it cleanly.
			s.firstClusterOff = elemStart
			if err := s.seekReader(elemStart); err != nil {
				return err
			}
			goto doneHeaders
		default:
			if unknown {
				// Skip unknown-sized non-cluster wrapper by descending.
				continue
			}
			if err := s.skipBytes(size, false); err != nil {
				return fmt.Errorf("skip webm element 0x%x: %w", id, err)
			}
		}
	}

doneHeaders:
	if !foundOpus && s.audioTrackNum == 0 {
		return errors.New("webm stream does not contain an Opus audio track")
	}

	var dur time.Duration
	if durationTicks > 0 {
		ns := durationTicks * float64(s.timestampScale)
		if ns > 0 && ns < float64(math.MaxInt64) {
			dur = time.Duration(ns)
		}
	}
	if dur <= 0 {
		dur = fallbackDuration
	}
	if dur > 0 {
		s.totalSamples = int(beep.SampleRate(opusSampleRate).N(dur))
	}
	return nil
}

func (s *webmOpusStreamer) parseInfo(endOff int64, durationTicks *float64) error {
	for s.curOff < endOff {
		id, size, unknown, err := s.readElementHeader()
		if err != nil {
			return err
		}
		if unknown {
			break
		}
		switch id {
		case ebmlIDTimestampScale:
			v, err := s.readUint(size)
			if err != nil {
				return err
			}
			if v > 0 {
				s.timestampScale = v
			}
		case ebmlIDDuration:
			f, err := s.readFloat(size)
			if err != nil {
				return err
			}
			*durationTicks = f
		default:
			if err := s.skipBytes(size, false); err != nil {
				return err
			}
		}
	}
	return s.seekReader(endOff)
}

func (s *webmOpusStreamer) parseTracks(endOff int64) (bool, error) {
	foundOpus := false
	for s.curOff < endOff {
		id, size, unknown, err := s.readElementHeader()
		if err != nil {
			return false, err
		}
		if unknown {
			break
		}
		if id != ebmlIDTrackEntry {
			if err := s.skipBytes(size, false); err != nil {
				return false, err
			}
			continue
		}

		entryEnd := s.curOff + int64(size)
		var (
			trackNum   uint64
			trackType  uint64
			codecID    string
			codecDelay uint64
			channels   uint64 = 2
		)
		for s.curOff < entryEnd {
			cid, csize, cunk, err := s.readElementHeader()
			if err != nil {
				return false, err
			}
			if cunk {
				break
			}
			switch cid {
			case ebmlIDTrackNumber:
				trackNum, err = s.readUint(csize)
			case ebmlIDTrackType:
				trackType, err = s.readUint(csize)
			case ebmlIDCodecID:
				var b []byte
				b, err = s.readExact(csize)
				codecID = strings.TrimRight(string(b), "\x00")
			case ebmlIDCodecDelay:
				codecDelay, err = s.readUint(csize)
			case ebmlIDAudio:
				audioEnd := s.curOff + int64(csize)
				for s.curOff < audioEnd {
					aid, asize, aunk, aerr := s.readElementHeader()
					if aerr != nil {
						return false, aerr
					}
					if aunk {
						break
					}
					if aid == ebmlIDChannels {
						channels, aerr = s.readUint(asize)
						if aerr != nil {
							return false, aerr
						}
					} else if aerr = s.skipBytes(asize, false); aerr != nil {
						return false, aerr
					}
				}
				err = s.seekReader(audioEnd)
			default:
				err = s.skipBytes(csize, false)
			}
			if err != nil {
				return false, err
			}
		}
		if err := s.seekReader(entryEnd); err != nil {
			return false, err
		}

		if trackType == 2 && codecID == "A_OPUS" {
			s.audioTrackNum = trackNum
			if channels == 1 {
				s.channels = 1
			} else {
				s.channels = 2
			}
			if codecDelay > 0 {
				s.preSkipSamples = int((codecDelay * opusSampleRate) / 1_000_000_000)
			}
			foundOpus = true
		}
	}
	return foundOpus, s.seekReader(endOff)
}

func (s *webmOpusStreamer) Stream(samples [][2]float64) (int, bool) {
	if s.err != nil || s.eof {
		return 0, false
	}

	filled := 0
	for filled < len(samples) {
		if len(s.pcmPending) == 0 {
			if !s.decodeNextPacket() {
				break
			}
			continue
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
		if s.pos > s.totalSamples {
			s.totalSamples = s.pos
		}
		return filled, true
	}
	return 0, false
}

func (s *webmOpusStreamer) decodeNextPacket() bool {
	for {
		pkt, ok := s.nextOpusPacket()
		if !ok {
			return false
		}
		if len(pkt) == 0 {
			continue
		}

		n, err := s.dec.Decode(pkt, s.pcmScratch)
		if err != nil {
			// Skip corrupted packet gracefully and continue.
			continue
		}
		if n <= 0 {
			continue
		}

		if s.skipSamples > 0 {
			if s.skipSamples >= n {
				s.skipSamples -= n
				continue
			}
			start := s.skipSamples * s.channels
			s.skipSamples = 0
			s.pcmPending = s.pcmScratch[start : n*s.channels]
			return true
		}

		s.pcmPending = s.pcmScratch[:n*s.channels]
		return true
	}
}

func (s *webmOpusStreamer) nextOpusPacket() ([]byte, bool) {
	for {
		if len(s.packetQueue) > 0 {
			pkt := s.packetQueue[0]
			s.packetQueue = s.packetQueue[1:]
			return pkt, true
		}

		elemStart := s.curOff
		id, size, unknown, err := s.readElementHeader()
		if err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				s.eof = true
			} else {
				s.err = err
			}
			return nil, false
		}

		switch id {
		case ebmlIDCluster:
			// Descend into Cluster children; timestamp will be read in ebmlIDClusterTime.
			s.recordCluster(elemStart, -1)
			continue
		case ebmlIDClusterTime:
			ts, err := s.readUint(size)
			if err != nil {
				s.setReadErr(err)
				return nil, false
			}
			s.clusterTime = ts
			samplePos := int((ts * s.timestampScale * opusSampleRate) / 1_000_000_000)
			s.updateLatestClusterSample(samplePos)
		case ebmlIDSimpleBlock, ebmlIDBlock:
			if unknown {
				s.err = errors.New("webm block with unknown size")
				return nil, false
			}
			data, err := s.readExact(size)
			if err != nil {
				s.setReadErr(err)
				return nil, false
			}
			s.parseBlockFrames(data)
		case ebmlIDBlockGroup:
			// Descend into BlockGroup to find Block (0xA1).
			continue
		case ebmlIDSegment:
			continue
		default:
			if unknown {
				continue
			}
			if err := s.skipBytes(size, false); err != nil {
				s.setReadErr(err)
				return nil, false
			}
		}
	}
}

func (s *webmOpusStreamer) setReadErr(err error) {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		s.eof = true
	} else {
		s.err = err
	}
}

func (s *webmOpusStreamer) recordCluster(off int64, samplePos int) {
	n := len(s.clusters)
	if n > 0 && s.clusters[n-1].offset == off {
		if samplePos >= 0 {
			s.clusters[n-1].samplePos = samplePos
		}
		return
	}
	// Check if already indexed
	idx := sort.Search(n, func(i int) bool { return s.clusters[i].offset >= off })
	if idx < n && s.clusters[idx].offset == off {
		if samplePos >= 0 {
			s.clusters[idx].samplePos = samplePos
		}
		return
	}
	pt := webmClusterPoint{offset: off, samplePos: samplePos}
	s.clusters = append(s.clusters, webmClusterPoint{})
	copy(s.clusters[idx+1:], s.clusters[idx:])
	s.clusters[idx] = pt
}

func (s *webmOpusStreamer) updateLatestClusterSample(samplePos int) {
	// Update the closest cluster with samplePos == -1 (the one we just entered).
	for i := len(s.clusters) - 1; i >= 0; i-- {
		if s.clusters[i].samplePos < 0 {
			s.clusters[i].samplePos = samplePos
			return
		}
	}
}

func (s *webmOpusStreamer) parseBlockFrames(data []byte) {
	trackNum, n, ok := parseVINTFromSlice(data)
	if !ok || n+3 > len(data) {
		return
	}
	if s.audioTrackNum != 0 && trackNum != s.audioTrackNum {
		return
	}
	flags := data[n+2]
	pos := n + 3

	lacing := (flags >> 1) & 0x03
	switch lacing {
	case 0: // No lacing: single Opus packet
		if pos < len(data) {
			s.packetQueue = append(s.packetQueue, data[pos:])
		}
	case 1: // Xiph lacing
		if pos >= len(data) {
			return
		}
		numFrames := int(data[pos]) + 1
		pos++
		sizes := make([]int, numFrames-1)
		for i := 0; i < numFrames-1; i++ {
			sz := 0
			for pos < len(data) {
				b := int(data[pos])
				pos++
				sz += b
				if b < 255 {
					break
				}
			}
			sizes[i] = sz
		}
		for _, sz := range sizes {
			if pos+sz > len(data) {
				return
			}
			s.packetQueue = append(s.packetQueue, data[pos:pos+sz])
			pos += sz
		}
		if pos < len(data) {
			s.packetQueue = append(s.packetQueue, data[pos:])
		}
	case 2: // Fixed-size lacing
		if pos >= len(data) {
			return
		}
		numFrames := int(data[pos]) + 1
		pos++
		rem := len(data) - pos
		if numFrames <= 0 || rem%numFrames != 0 {
			return
		}
		frameLen := rem / numFrames
		for i := 0; i < numFrames; i++ {
			s.packetQueue = append(s.packetQueue, data[pos:pos+frameLen])
			pos += frameLen
		}
	case 3: // EBML lacing
		if pos >= len(data) {
			return
		}
		numFrames := int(data[pos]) + 1
		pos++
		if numFrames <= 1 {
			if pos < len(data) {
				s.packetQueue = append(s.packetQueue, data[pos:])
			}
			return
		}
		sizes := make([]int, numFrames-1)
		firstVal, vn, ok := parseVINTFromSlice(data[pos:])
		if !ok {
			return
		}
		pos += vn
		curSize := int64(firstVal)
		sizes[0] = int(curSize)
		for i := 1; i < numFrames-1; i++ {
			delta, dn, ok := parseSignedVINTFromSlice(data[pos:])
			if !ok {
				return
			}
			pos += dn
			curSize += delta
			if curSize < 0 {
				return
			}
			sizes[i] = int(curSize)
		}
		for _, sz := range sizes {
			if pos+sz > len(data) {
				return
			}
			s.packetQueue = append(s.packetQueue, data[pos:pos+sz])
			pos += sz
		}
		if pos < len(data) {
			s.packetQueue = append(s.packetQueue, data[pos:])
		}
	}
}

func (s *webmOpusStreamer) Err() error {
	return s.err
}

func (s *webmOpusStreamer) Len() int {
	return s.totalSamples
}

func (s *webmOpusStreamer) Position() int {
	return s.pos
}

func (s *webmOpusStreamer) Seek(p int) error {
	if p < 0 {
		p = 0
	}
	if s.totalSamples > 0 && p > s.totalSamples {
		p = s.totalSamples
	}
	if s.firstClusterOff < 0 {
		return errors.New("webm stream has no clusters")
	}

	s.eof = false
	s.err = nil
	s.packetQueue = s.packetQueue[:0]
	s.pcmPending = nil

	if p == 0 {
		if err := s.seekReader(s.firstClusterOff); err != nil {
			return err
		}
		s.dec.Reset()
		s.skipSamples = s.preSkipSamples
		s.pos = 0
		return nil
	}

	// Choose a cluster at or before (p - preRoll) so Opus decoder state warms up cleanly.
	wantSample := p - opusSeekPreRoll
	if wantSample < 0 {
		wantSample = 0
	}

	// Fast-forward scan clusters if our index does not yet reach wantSample.
	// On a progressive download, stop at the currently buffered frontier instead of blocking UI seeks.
	bufferLimited, err := s.scanClustersUntil(wantSample)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return err
	}

	chosenOff := s.firstClusterOff
	chosenSample := 0
	for _, cl := range s.clusters {
		if cl.samplePos >= 0 && cl.samplePos <= wantSample {
			chosenOff = cl.offset
			chosenSample = cl.samplePos
		} else if cl.samplePos > wantSample {
			break
		}
	}

	if err := s.seekReader(chosenOff); err != nil {
		return err
	}
	s.dec.Reset()

	// If the progressive download has not yet buffered up to wantSample, jump to the furthest
	// buffered cluster directly so we don't discard/block across unbuffered audio.
	if bufferLimited && chosenSample < wantSample {
		s.skipSamples = 0
		if chosenOff == s.firstClusterOff {
			s.skipSamples = s.preSkipSamples
		}
		s.pos = chosenSample
		return nil
	}

	// Trim from chosenCluster start up to exact target sample p.
	trim := p - chosenSample
	if chosenOff == s.firstClusterOff {
		trim += s.preSkipSamples
	}
	if trim < 0 {
		trim = 0
	}
	s.skipSamples = trim
	s.pos = p
	return nil
}

type progressiveBufferReader interface {
	AvailableBytes() (written int64, done bool)
}

// scanClustersUntil scans ahead skipping block payloads (no Opus decoding) to index clusters
// up to targetSample. Returns bufferLimited=true only when scanning stopped early at the
// currently buffered frontier of an in-progress download.
func (s *webmOpusStreamer) scanClustersUntil(targetSample int) (bufferLimited bool, err error) {
	if len(s.clusters) > 0 {
		last := s.clusters[len(s.clusters)-1]
		if last.samplePos >= targetSample {
			return false, nil
		}
		if err := s.seekReader(last.offset); err != nil {
			return false, err
		}
	} else {
		if err := s.seekReader(s.firstClusterOff); err != nil {
			return false, err
		}
	}

	pbr, hasBufLimit := s.r.(progressiveBufferReader)

	for {
		if hasBufLimit {
			avail, done := pbr.AvailableBytes()
			// Leave small headroom for an element header (up to 12 bytes) before blocking.
			if !done && s.curOff+16 > avail {
				return true, nil
			}
		}

		elemStart := s.curOff
		id, size, unknown, err := s.readElementHeader()
		if err != nil {
			return false, err
		}
		switch id {
		case ebmlIDCluster:
			s.recordCluster(elemStart, -1)
			continue
		case ebmlIDClusterTime:
			if hasBufLimit {
				avail, done := pbr.AvailableBytes()
				if !done && s.curOff+int64(size) > avail {
					return true, nil
				}
			}
			ts, err := s.readUint(size)
			if err != nil {
				return false, err
			}
			samplePos := int((ts * s.timestampScale * opusSampleRate) / 1_000_000_000)
			s.updateLatestClusterSample(samplePos)
			if samplePos >= targetSample {
				return false, nil
			}
		case ebmlIDSegment:
			continue
		default:
			if unknown {
				continue
			}
			if hasBufLimit {
				avail, done := pbr.AvailableBytes()
				if !done && s.curOff+int64(size) > avail {
					return true, nil
				}
			}
			if err := s.skipBytes(size, false); err != nil {
				return false, err
			}
		}
	}
}

func (s *webmOpusStreamer) Close() error {
	if s.closer != nil {
		return s.closer.Close()
	}
	return nil
}

// --- Low-level EBML reader helpers ---

func (s *webmOpusStreamer) readByte() (byte, error) {
	var b [1]byte
	if _, err := io.ReadFull(s.r, b[:]); err != nil {
		return 0, err
	}
	s.curOff++
	return b[0], nil
}

func (s *webmOpusStreamer) readExact(n uint64) ([]byte, error) {
	if n > 32*1024*1024 {
		return nil, fmt.Errorf("webm element too large: %d", n)
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(s.r, buf); err != nil {
		return nil, err
	}
	s.curOff += int64(n)
	return buf, nil
}

func (s *webmOpusStreamer) skipBytes(n uint64, unknown bool) error {
	if unknown || n == 0 {
		return nil
	}
	return s.seekReader(s.curOff + int64(n))
}

func (s *webmOpusStreamer) seekReader(off int64) error {
	pos, err := s.r.Seek(off, io.SeekStart)
	if err != nil {
		return err
	}
	s.curOff = pos
	return nil
}

func (s *webmOpusStreamer) readElementHeader() (id uint64, size uint64, unknown bool, err error) {
	b0, err := s.readByte()
	if err != nil {
		return 0, 0, false, err
	}
	if b0 == 0 {
		return 0, 0, false, errors.New("invalid ebml element ID")
	}
	idWidth := vintWidth(b0)
	if idWidth < 1 || idWidth > 4 {
		return 0, 0, false, fmt.Errorf("invalid ebml ID width: %d", idWidth)
	}
	id = uint64(b0)
	for i := 1; i < idWidth; i++ {
		b, err := s.readByte()
		if err != nil {
			return 0, 0, false, err
		}
		id = (id << 8) | uint64(b)
	}

	s0, err := s.readByte()
	if err != nil {
		return 0, 0, false, err
	}
	if s0 == 0 {
		return 0, 0, false, errors.New("invalid ebml size byte")
	}
	szWidth := vintWidth(s0)
	if szWidth < 1 || szWidth > 8 {
		return 0, 0, false, fmt.Errorf("invalid ebml size width: %d", szWidth)
	}
	mask := byte(0xFF >> uint(szWidth))
	size = uint64(s0 & mask)
	for i := 1; i < szWidth; i++ {
		b, err := s.readByte()
		if err != nil {
			return 0, 0, false, err
		}
		size = (size << 8) | uint64(b)
	}
	unknownVal := (uint64(1) << uint(7*szWidth)) - 1
	if size == unknownVal {
		unknown = true
		size = 0
	}
	return id, size, unknown, nil
}

func (s *webmOpusStreamer) readUint(n uint64) (uint64, error) {
	if n == 0 {
		return 0, nil
	}
	if n > 8 {
		return 0, fmt.Errorf("ebml uint too wide: %d", n)
	}
	b, err := s.readExact(n)
	if err != nil {
		return 0, err
	}
	var v uint64
	for _, x := range b {
		v = (v << 8) | uint64(x)
	}
	return v, nil
}

func (s *webmOpusStreamer) readFloat(n uint64) (float64, error) {
	b, err := s.readExact(n)
	if err != nil {
		return 0, err
	}
	switch n {
	case 4:
		return float64(math.Float32frombits(binary.BigEndian.Uint32(b))), nil
	case 8:
		return math.Float64frombits(binary.BigEndian.Uint64(b)), nil
	default:
		return 0, nil
	}
}

func vintWidth(b byte) int {
	for i := 0; i < 8; i++ {
		if b&(0x80>>uint(i)) != 0 {
			return i + 1
		}
	}
	return 0
}

func parseVINTFromSlice(data []byte) (uint64, int, bool) {
	if len(data) == 0 || data[0] == 0 {
		return 0, 0, false
	}
	w := vintWidth(data[0])
	if w < 1 || w > 8 || w > len(data) {
		return 0, 0, false
	}
	mask := byte(0xFF >> uint(w))
	v := uint64(data[0] & mask)
	for i := 1; i < w; i++ {
		v = (v << 8) | uint64(data[i])
	}
	return v, w, true
}

func parseSignedVINTFromSlice(data []byte) (int64, int, bool) {
	u, w, ok := parseVINTFromSlice(data)
	if !ok {
		return 0, 0, false
	}
	bias := int64((uint64(1) << uint(7*w-1)) - 1)
	return int64(u) - bias, w, true
}
