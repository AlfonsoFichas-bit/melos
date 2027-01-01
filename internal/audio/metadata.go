package audio

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
)

// Metadata holds extracted audio tags, duration, and optional album cover image.
type Metadata struct {
	Title     string
	Artist    string
	Album     string
	Duration  time.Duration
	Cover     image.Image
	CoverHash string
}

// SupportedExtensions lists audio extensions supported by the player.
var SupportedExtensions = map[string]bool{
	".mp3":  true,
	".wav":  true,
	".flac": true,
	".ogg":  true,
	".m4a":  true,
}

// IsSupportedAudio reports whether path has a supported audio extension.
func IsSupportedAudio(path string) bool {
	return SupportedExtensions[strings.ToLower(filepath.Ext(path))]
}

// ReadMetadata extracts tags, embedded/folder artwork, and duration from an audio file.
func ReadMetadata(path string) Metadata {
	meta := fallbackMetadataFromPath(path)

	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".mp3":
		parseID3(path, &meta)
	case ".flac":
		parseFLAC(path, &meta)
	case ".ogg":
		parseOggVorbis(path, &meta)
	case ".wav":
		parseWAVInfo(path, &meta)
	case ".m4a":
		parseM4AMetadata(path, &meta)
	}

	if meta.Cover == nil {
		meta.Cover, meta.CoverHash = loadFolderCover(filepath.Dir(path))
	}

	if meta.Duration <= 0 {
		meta.Duration = ProbeDuration(path)
	}

	return meta
}

// ProbeDuration opens and inspects the audio stream to determine exact duration.
func ProbeDuration(path string) time.Duration {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()

	streamer, format, err := DecodeByExt(f, path)
	if err != nil {
		return 0
	}
	defer func() { _ = streamer.Close() }()

	length := streamer.Len()
	if length <= 0 || format.SampleRate <= 0 {
		return 0
	}
	return format.SampleRate.D(length)
}

func fallbackMetadataFromPath(path string) Metadata {
	base := filepath.Base(path)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	name = strings.TrimSpace(name)

	title := name
	artist := "Unknown Artist"

	// Try "Artist - Title" or "01 - Artist - Title"
	parts := strings.Split(name, " - ")
	if len(parts) == 2 {
		left := stripLeadingTrackNumber(parts[0])
		right := strings.TrimSpace(parts[1])
		if left != "" && right != "" {
			if isMostlyNumeric(strings.TrimSpace(parts[0])) {
				title = right
			} else {
				artist = left
				title = right
			}
		}
	} else if len(parts) >= 3 {
		if isMostlyNumeric(strings.TrimSpace(parts[0])) {
			artist = strings.TrimSpace(parts[1])
			title = strings.TrimSpace(strings.Join(parts[2:], " - "))
		} else {
			artist = strings.TrimSpace(parts[0])
			title = strings.TrimSpace(strings.Join(parts[1:], " - "))
		}
	} else {
		title = stripLeadingTrackNumber(name)
		if title == "" {
			title = name
		}
	}

	return Metadata{
		Title:  title,
		Artist: artist,
	}
}

func isMostlyNumeric(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && r != '.' && r != ' ' && r != '-' {
			return false
		}
	}
	return true
}

func stripLeadingTrackNumber(s string) string {
	s = strings.TrimSpace(s)
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i > 3 || i >= len(s) {
		return s
	}
	rest := s[i:]
	if strings.HasPrefix(rest, ". ") || strings.HasPrefix(rest, "- ") || strings.HasPrefix(rest, ") ") || strings.HasPrefix(rest, " ") {
		return strings.TrimSpace(strings.TrimLeft(rest, ".-) "))
	}
	return s
}

func loadFolderCover(dir string) (image.Image, string) {
	candidates := []string{
		"cover.jpg", "cover.jpeg", "cover.png",
		"folder.jpg", "folder.jpeg", "folder.png",
		"front.jpg", "front.jpeg", "front.png",
		"album.jpg", "album.jpeg", "album.png",
		"artwork.jpg", "artwork.jpeg", "artwork.png",
		"Cover.jpg", "Cover.png", "Folder.jpg", "Folder.png",
	}
	for _, name := range candidates {
		p := filepath.Join(dir, name)
		f, err := os.Open(p)
		if err != nil {
			continue
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err == nil && img != nil {
			return img, "file:" + p
		}
	}
	return nil, ""
}

func hashImageBytes(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// --- ID3v2 / ID3v1 parser for MP3 ---

func parseID3(path string, meta *Metadata) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	header := make([]byte, 10)
	if _, err := io.ReadFull(f, header); err != nil {
		return
	}

	if string(header[0:3]) == "ID3" {
		version := header[3]
		flags := header[5]
		tagSize := int(decodeSyncsafe(header[6:10]))
		if tagSize > 0 && tagSize <= 24*1024*1024 {
			tagData := make([]byte, tagSize)
			if _, err := io.ReadFull(f, tagData); err == nil {
				parseID3v2Frames(version, flags, tagData, meta)
				return
			}
		}
	}

	// Fallback to ID3v1 at end of file
	if stat, err := f.Stat(); err == nil && stat.Size() >= 128 {
		buf := make([]byte, 128)
		if _, err := f.ReadAt(buf, stat.Size()-128); err == nil && string(buf[0:3]) == "TAG" {
			if t := cleanNullString(buf[3:33]); t != "" {
				meta.Title = t
			}
			if a := cleanNullString(buf[33:63]); a != "" {
				meta.Artist = a
			}
			if al := cleanNullString(buf[63:93]); al != "" {
				meta.Album = al
			}
		}
	}
}

func parseID3v2Frames(version byte, flags byte, data []byte, meta *Metadata) {
	pos := 0
	// Skip extended header if present
	if (flags&0x40) != 0 && len(data) >= 4 {
		var extSize int
		if version == 4 {
			extSize = int(decodeSyncsafe(data[0:4]))
		} else {
			extSize = int(binary.BigEndian.Uint32(data[0:4])) + 4
		}
		if extSize > 0 && extSize < len(data) {
			pos = extSize
		}
	}

	for pos < len(data) {
		if data[pos] == 0 {
			break // padding reached
		}

		var frameID string
		var frameSize int
		var headerLen int

		if version == 2 {
			if pos+6 > len(data) {
				break
			}
			frameID = string(data[pos : pos+3])
			frameSize = int(data[pos+3])<<16 | int(data[pos+4])<<8 | int(data[pos+5])
			headerLen = 6
		} else {
			if pos+10 > len(data) {
				break
			}
			frameID = string(data[pos : pos+4])
			if version == 4 && (data[pos+4]&0x80 == 0 && data[pos+5]&0x80 == 0 && data[pos+6]&0x80 == 0 && data[pos+7]&0x80 == 0) {
				frameSize = int(decodeSyncsafe(data[pos+4 : pos+8]))
			} else {
				frameSize = int(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
			}
			headerLen = 10
		}

		if frameSize <= 0 || pos+headerLen+frameSize > len(data) {
			break
		}

		payload := data[pos+headerLen : pos+headerLen+frameSize]
		pos += headerLen + frameSize

		switch frameID {
		case "TIT2", "TT2":
			if s := decodeID3Text(payload); s != "" {
				meta.Title = s
			}
		case "TPE1", "TP1":
			if s := decodeID3Text(payload); s != "" {
				meta.Artist = s
			}
		case "TALB", "TAL":
			if s := decodeID3Text(payload); s != "" {
				meta.Album = s
			}
		case "APIC":
			if meta.Cover == nil {
				if img, h := decodeID3APIC(payload); img != nil {
					meta.Cover = img
					meta.CoverHash = h
				}
			}
		case "PIC":
			if meta.Cover == nil {
				if img, h := decodeID3v22PIC(payload); img != nil {
					meta.Cover = img
					meta.CoverHash = h
				}
			}
		}
	}
}

func decodeSyncsafe(b []byte) uint32 {
	return uint32(b[0]&0x7f)<<21 | uint32(b[1]&0x7f)<<14 | uint32(b[2]&0x7f)<<7 | uint32(b[3]&0x7f)
}

func decodeID3Text(payload []byte) string {
	if len(payload) < 2 {
		return ""
	}
	enc := payload[0]
	raw := payload[1:]
	return strings.TrimSpace(decodeEncodedText(enc, raw))
}

func decodeEncodedText(enc byte, raw []byte) string {
	switch enc {
	case 0: // ISO-8859-1
		raw = bytes.TrimRight(raw, "\x00")
		runes := make([]rune, len(raw))
		for i, b := range raw {
			runes[i] = rune(b)
		}
		return string(runes)
	case 1, 2: // UTF-16 with BOM or UTF-16BE
		return decodeUTF16Bytes(raw, enc == 2)
	case 3: // UTF-8
		return string(bytes.TrimRight(raw, "\x00"))
	default:
		return string(bytes.TrimRight(raw, "\x00"))
	}
}

func decodeUTF16Bytes(raw []byte, defaultBE bool) string {
	if len(raw) < 2 {
		return ""
	}
	bigEndian := defaultBE
	if raw[0] == 0xFF && raw[1] == 0xFE {
		bigEndian = false
		raw = raw[2:]
	} else if raw[0] == 0xFE && raw[1] == 0xFF {
		bigEndian = true
		raw = raw[2:]
	}
	u16 := make([]uint16, 0, len(raw)/2)
	for i := 0; i+1 < len(raw); i += 2 {
		var v uint16
		if bigEndian {
			v = binary.BigEndian.Uint16(raw[i : i+2])
		} else {
			v = binary.LittleEndian.Uint16(raw[i : i+2])
		}
		if v == 0 {
			break
		}
		u16 = append(u16, v)
	}
	return string(utf16.Decode(u16))
}

func decodeID3APIC(payload []byte) (image.Image, string) {
	if len(payload) < 4 {
		return nil, ""
	}
	enc := payload[0]
	idx := 1
	// Skip MIME type (null-terminated ASCII)
	mimeEnd := bytes.IndexByte(payload[idx:], 0)
	if mimeEnd < 0 {
		return nil, ""
	}
	idx += mimeEnd + 1
	if idx >= len(payload) {
		return nil, ""
	}
	// Skip picture type byte
	idx++
	if idx >= len(payload) {
		return nil, ""
	}
	// Skip description (null-terminated according to encoding)
	if enc == 1 || enc == 2 {
		for idx+1 < len(payload) {
			if payload[idx] == 0 && payload[idx+1] == 0 {
				idx += 2
				break
			}
			idx += 2
		}
	} else {
		descEnd := bytes.IndexByte(payload[idx:], 0)
		if descEnd < 0 {
			return nil, ""
		}
		idx += descEnd + 1
	}
	if idx >= len(payload) {
		return nil, ""
	}
	raw := payload[idx:]
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, ""
	}
	return img, hashImageBytes(raw)
}

func decodeID3v22PIC(payload []byte) (image.Image, string) {
	// enc (1) + format (3) + picType (1) + desc (null-terminated) + img data
	if len(payload) < 6 {
		return nil, ""
	}
	enc := payload[0]
	idx := 5
	if enc == 1 || enc == 2 {
		for idx+1 < len(payload) {
			if payload[idx] == 0 && payload[idx+1] == 0 {
				idx += 2
				break
			}
			idx += 2
		}
	} else {
		descEnd := bytes.IndexByte(payload[idx:], 0)
		if descEnd < 0 {
			return nil, ""
		}
		idx += descEnd + 1
	}
	if idx >= len(payload) {
		return nil, ""
	}
	raw := payload[idx:]
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, ""
	}
	return img, hashImageBytes(raw)
}

func cleanNullString(b []byte) string {
	return strings.TrimSpace(string(bytes.TrimRight(b, "\x00 ")))
}

// --- FLAC metadata block parser ---

func parseFLAC(path string, meta *Metadata) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	magic := make([]byte, 4)
	if _, err := io.ReadFull(f, magic); err != nil || string(magic) != "fLaC" {
		return
	}

	hdr := make([]byte, 4)
	for {
		if _, err := io.ReadFull(f, hdr); err != nil {
			return
		}
		isLast := (hdr[0] & 0x80) != 0
		blockType := hdr[0] & 0x7F
		blockLen := int(hdr[1])<<16 | int(hdr[2])<<8 | int(hdr[3])

		if blockLen < 0 || blockLen > 24*1024*1024 {
			return
		}

		switch blockType {
		case 4: // VORBIS_COMMENT
			buf := make([]byte, blockLen)
			if _, err := io.ReadFull(f, buf); err == nil {
				parseVorbisComments(buf, meta)
			}
		case 6: // PICTURE
			buf := make([]byte, blockLen)
			if _, err := io.ReadFull(f, buf); err == nil && meta.Cover == nil {
				if img, h := decodeFLACPictureBlock(buf); img != nil {
					meta.Cover = img
					meta.CoverHash = h
				}
			}
		default:
			if _, err := f.Seek(int64(blockLen), io.SeekCurrent); err != nil {
				return
			}
		}

		if isLast {
			return
		}
	}
}

func parseVorbisComments(data []byte, meta *Metadata) {
	pos := 0
	if pos+4 > len(data) {
		return
	}
	vendorLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
	pos += 4 + vendorLen
	if pos+4 > len(data) {
		return
	}
	commentCount := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
	pos += 4

	for i := 0; i < commentCount; i++ {
		if pos+4 > len(data) {
			break
		}
		cLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		pos += 4
		if cLen < 0 || pos+cLen > len(data) {
			break
		}
		entry := string(data[pos : pos+cLen])
		pos += cLen

		eq := strings.IndexByte(entry, '=')
		if eq <= 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(entry[:eq]))
		val := strings.TrimSpace(entry[eq+1:])
		if val == "" {
			continue
		}
		switch key {
		case "TITLE":
			meta.Title = val
		case "ARTIST":
			meta.Artist = val
		case "ALBUM":
			meta.Album = val
		case "METADATA_BLOCK_PICTURE":
			if meta.Cover == nil {
				if raw, err := base64.StdEncoding.DecodeString(val); err == nil {
					if img, h := decodeFLACPictureBlock(raw); img != nil {
						meta.Cover = img
						meta.CoverHash = h
					}
				}
			}
		}
	}
}

func decodeFLACPictureBlock(data []byte) (image.Image, string) {
	pos := 0
	if len(data) < 32 {
		return nil, ""
	}
	pos += 4 // picture type
	mimeLen := int(binary.BigEndian.Uint32(data[pos : pos+4]))
	pos += 4 + mimeLen
	if pos+4 > len(data) {
		return nil, ""
	}
	descLen := int(binary.BigEndian.Uint32(data[pos : pos+4]))
	pos += 4 + descLen
	// width(4), height(4), depth(4), colors(4)
	pos += 16
	if pos+4 > len(data) {
		return nil, ""
	}
	imgLen := int(binary.BigEndian.Uint32(data[pos : pos+4]))
	pos += 4
	if imgLen <= 0 || pos+imgLen > len(data) {
		return nil, ""
	}
	raw := data[pos : pos+imgLen]
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, ""
	}
	return img, hashImageBytes(raw)
}

// --- OGG Vorbis comment parser ---

func parseOggVorbis(path string, meta *Metadata) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	// Read Ogg pages to assemble Vorbis header packets (typically within first ~2MB even with cover art).
	var packetBuf bytes.Buffer
	const maxPages = 64
	header := make([]byte, 27)

	for page := 0; page < maxPages; page++ {
		if _, err := io.ReadFull(f, header); err != nil {
			return
		}
		if string(header[0:4]) != "OggS" {
			return
		}
		segCount := int(header[26])
		segTable := make([]byte, segCount)
		if _, err := io.ReadFull(f, segTable); err != nil {
			return
		}

		for _, segLen := range segTable {
			if segLen > 0 {
				chunk := make([]byte, segLen)
				if _, err := io.ReadFull(f, chunk); err != nil {
					return
				}
				packetBuf.Write(chunk)
			}
			if segLen < 255 {
				pkt := packetBuf.Bytes()
				if len(pkt) > 7 && pkt[0] == 3 && string(pkt[1:7]) == "vorbis" {
					parseVorbisComments(pkt[7:], meta)
					return
				}
				packetBuf.Reset()
			}
		}
	}
}

// --- WAV RIFF LIST/INFO parser ---

func parseWAVInfo(path string, meta *Metadata) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	riff := make([]byte, 12)
	if _, err := io.ReadFull(f, riff); err != nil {
		return
	}
	if string(riff[0:4]) != "RIFF" || string(riff[8:12]) != "WAVE" {
		return
	}

	chunkHdr := make([]byte, 8)
	for {
		if _, err := io.ReadFull(f, chunkHdr); err != nil {
			return
		}
		id := string(chunkHdr[0:4])
		size := int64(binary.LittleEndian.Uint32(chunkHdr[4:8]))
		if size < 0 {
			return
		}

		if id == "LIST" && size >= 4 && size <= 1024*1024 {
			buf := make([]byte, size)
			if _, err := io.ReadFull(f, buf); err != nil {
				return
			}
			if string(buf[0:4]) == "INFO" {
				pos := 4
				for pos+8 <= len(buf) {
					subID := string(buf[pos : pos+4])
					subSize := int(binary.LittleEndian.Uint32(buf[pos+4 : pos+8]))
					pos += 8
					if subSize < 0 || pos+subSize > len(buf) {
						break
					}
					val := cleanNullString(buf[pos : pos+subSize])
					pos += subSize
					if subSize%2 == 1 {
						pos++
					}
					if val == "" {
						continue
					}
					switch subID {
					case "INAM":
						meta.Title = val
					case "IART":
						meta.Artist = val
					case "IPRD":
						meta.Album = val
					}
				}
			}
		} else {
			skip := size
			if skip%2 == 1 {
				skip++
			}
			if _, err := f.Seek(skip, io.SeekCurrent); err != nil {
				return
			}
		}
	}
}

// --- MP4/M4A iTunes (moov/udta/meta/ilst) metadata & cover art parser ---

func parseM4AMetadata(path string, meta *Metadata) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	stat, err := f.Stat()
	if err != nil || stat.Size() < 8 {
		return
	}

	parseMP4Boxes(f, 0, stat.Size(), 0, meta)
}

func parseMP4Boxes(f *os.File, start, end int64, depth int, meta *Metadata) {
	if depth > 6 {
		return
	}
	hdr := make([]byte, 8)
	pos := start
	for pos+8 <= end {
		if _, err := f.ReadAt(hdr, pos); err != nil {
			return
		}
		size := int64(binary.BigEndian.Uint32(hdr[0:4]))
		boxType := string(hdr[4:8])
		hdrLen := int64(8)

		if size == 1 {
			if pos+16 > end {
				return
			}
			ext := make([]byte, 8)
			if _, err := f.ReadAt(ext, pos+8); err != nil {
				return
			}
			size = int64(binary.BigEndian.Uint64(ext))
			hdrLen = 16
		} else if size == 0 {
			size = end - pos
		}
		if size < hdrLen || pos+size > end {
			return
		}

		bodyStart := pos + hdrLen
		bodyEnd := pos + size

		switch boxType {
		case "moov", "udta":
			parseMP4Boxes(f, bodyStart, bodyEnd, depth+1, meta)
		case "meta":
			// FullBox: skip 4-byte version+flags before child boxes.
			if bodyStart+4 <= bodyEnd {
				parseMP4Boxes(f, bodyStart+4, bodyEnd, depth+1, meta)
			}
		case "ilst":
			parseMP4Ilst(f, bodyStart, bodyEnd, meta)
			return
		}
		pos = bodyEnd
	}
}

func parseMP4Ilst(f *os.File, start, end int64, meta *Metadata) {
	hdr := make([]byte, 8)
	pos := start
	for pos+8 <= end {
		if _, err := f.ReadAt(hdr, pos); err != nil {
			return
		}
		size := int64(binary.BigEndian.Uint32(hdr[0:4]))
		itemType := string(hdr[4:8])
		if size < 8 || pos+size > end {
			return
		}
		itemEnd := pos + size

		// Look for child "data" atom inside the ilst item.
		dpos := pos + 8
		for dpos+16 <= itemEnd {
			if _, err := f.ReadAt(hdr, dpos); err != nil {
				break
			}
			dsize := int64(binary.BigEndian.Uint32(hdr[0:4]))
			dtype := string(hdr[4:8])
			if dsize < 16 || dpos+dsize > itemEnd {
				break
			}
			if dtype == "data" {
				payloadLen := dsize - 16
				if payloadLen > 0 && payloadLen <= 24*1024*1024 {
					payload := make([]byte, payloadLen)
					if _, err := f.ReadAt(payload, dpos+16); err == nil {
						switch itemType {
						case "\xa9nam":
							if s := strings.TrimSpace(string(payload)); s != "" {
								meta.Title = s
							}
						case "\xa9ART":
							if s := strings.TrimSpace(string(payload)); s != "" {
								meta.Artist = s
							}
						case "\xa9alb":
							if s := strings.TrimSpace(string(payload)); s != "" {
								meta.Album = s
							}
						case "covr":
							if meta.Cover == nil {
								if img, _, err := image.Decode(bytes.NewReader(payload)); err == nil && img != nil {
									meta.Cover = img
									meta.CoverHash = hashImageBytes(payload)
								}
							}
						}
					}
				}
				break
			}
			dpos += dsize
		}
		pos = itemEnd
	}
}
