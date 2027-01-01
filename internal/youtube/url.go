package youtube

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// URLKind identifies whether a YouTube / YouTube Music link points to a track or a playlist.
type URLKind int

const (
	KindNone URLKind = iota
	KindVideo
	KindPlaylist
)

// ParsedURL holds the normalized YouTube or YouTube Music identifiers extracted from user input.
type ParsedURL struct {
	Kind         URLKind
	VideoID      string
	PlaylistID   string
	CanonicalURL string
}

var (
	// ErrInvalidURL is returned when an input string is not a recognized YouTube / YT Music URL.
	ErrInvalidURL = errors.New("invalid YouTube or YouTube Music URL")

	videoIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)
	playlistIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{10,}$`)
)

// IsYouTubeURL reports whether raw looks like a YouTube or YouTube Music URL.
func IsYouTubeURL(raw string) bool {
	p, err := ParseURL(raw)
	return err == nil && p.Kind != KindNone
}

// ParseURL parses YouTube and YouTube Music video or playlist URLs.
// Supported forms include:
//   - https://www.youtube.com/watch?v=ID
//   - https://music.youtube.com/watch?v=ID[&list=LIST]
//   - https://youtu.be/ID
//   - https://www.youtube.com/shorts/ID
//   - https://www.youtube.com/embed/ID
//   - https://www.youtube.com/playlist?list=LIST
//   - https://music.youtube.com/playlist?list=LIST
func ParseURL(raw string) (ParsedURL, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ParsedURL{}, ErrInvalidURL
	}

	// Allow pasting URLs without scheme (e.g. "music.youtube.com/watch?v=...").
	if !strings.Contains(s, "://") && looksLikeYouTubeHostPrefix(s) {
		s = "https://" + s
	}

	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ParsedURL{}, ErrInvalidURL
	}

	host := strings.ToLower(u.Hostname())
	if !isYouTubeHost(host) {
		return ParsedURL{}, ErrInvalidURL
	}

	q := u.Query()
	videoID := strings.TrimSpace(q.Get("v"))
	listID := strings.TrimSpace(q.Get("list"))
	pathSegs := splitPath(u.Path)

	if host == "youtu.be" {
		if len(pathSegs) >= 1 && videoID == "" {
			videoID = pathSegs[0]
		}
	} else if len(pathSegs) >= 2 && videoID == "" {
		switch strings.ToLower(pathSegs[0]) {
		case "shorts", "embed", "live", "v":
			videoID = pathSegs[1]
		}
	}

	if videoID != "" && !videoIDPattern.MatchString(videoID) {
		videoID = ""
	}
	if listID != "" && !playlistIDPattern.MatchString(listID) {
		listID = ""
	}

	// Explicit /playlist URL -> always playlist.
	if len(pathSegs) >= 1 && strings.EqualFold(pathSegs[0], "playlist") {
		if listID == "" {
			return ParsedURL{}, ErrInvalidURL
		}
		return ParsedURL{
			Kind:         KindPlaylist,
			PlaylistID:   listID,
			CanonicalURL: "https://www.youtube.com/playlist?list=" + listID,
		}, nil
	}

	// /watch?v=ID&list=LIST: treat real playlists (PL, OLAK, UU, LL, FL) as playlists
	// while keeping VideoID so playback can start on the requested song.
	// Auto-generated mixes/radios (RD...) are resolved as single videos because
	// Innertube playlist browse does not return static lists for radio mixes.
	if listID != "" && isFetchablePlaylistID(listID) && videoID == "" {
		return ParsedURL{
			Kind:         KindPlaylist,
			PlaylistID:   listID,
			CanonicalURL: "https://www.youtube.com/playlist?list=" + listID,
		}, nil
	}

	if listID != "" && isFetchablePlaylistID(listID) && videoID != "" {
		return ParsedURL{
			Kind:         KindPlaylist,
			VideoID:      videoID,
			PlaylistID:   listID,
			CanonicalURL: "https://www.youtube.com/playlist?list=" + listID,
		}, nil
	}

	if videoID != "" {
		return ParsedURL{
			Kind:         KindVideo,
			VideoID:      videoID,
			CanonicalURL: CanonicalVideoURL(videoID),
		}, nil
	}

	return ParsedURL{}, ErrInvalidURL
}

// CanonicalVideoURL returns the standard watch URL for a video ID.
func CanonicalVideoURL(videoID string) string {
	return "https://www.youtube.com/watch?v=" + videoID
}

// CleanArtistName strips YouTube Music auto-generated channel suffixes like " - Topic".
func CleanArtistName(author string) string {
	a := strings.TrimSpace(author)
	if a == "" {
		return ""
	}
	for _, suffix := range []string{" - Topic", " - Tema", " - Tópico"} {
		if strings.HasSuffix(a, suffix) {
			trimmed := strings.TrimSpace(strings.TrimSuffix(a, suffix))
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return a
}

func isYouTubeHost(host string) bool {
	switch host {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be", "www.youtu.be":
		return true
	default:
		return false
	}
}

func looksLikeYouTubeHostPrefix(s string) bool {
	low := strings.ToLower(s)
	for _, prefix := range []string{
		"youtube.com/", "www.youtube.com/", "m.youtube.com/",
		"music.youtube.com/", "youtu.be/", "www.youtu.be/",
	} {
		if strings.HasPrefix(low, prefix) {
			return true
		}
	}
	return false
}

func splitPath(p string) []string {
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func isFetchablePlaylistID(listID string) bool {
	upper := strings.ToUpper(listID)
	// RD* are dynamic radio/mix queues rather than static playlists.
	if strings.HasPrefix(upper, "RD") {
		return false
	}
	return true
}
