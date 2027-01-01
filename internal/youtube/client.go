package youtube

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	yt "github.com/kkdai/youtube/v2"
	_ "golang.org/x/image/webp"
)

const (
	streamChunkSize  = 256 * yt.Size1Kb // small chunks for fast playback startup
	maxThumbBytes    = 6 * 1024 * 1024
	metadataTimeout  = 25 * time.Second
	thumbnailTimeout = 12 * time.Second
)

// TrackMeta holds metadata resolved from a YouTube / YouTube Music video or playlist entry.
type TrackMeta struct {
	VideoID   string
	Title     string
	Artist    string
	Album     string
	Duration  time.Duration
	SourceURL string
	ThumbURL  string
}

// ResolvedStream contains a ready-to-decode audio stream (either cached on disk or streaming progressively).
type ResolvedStream struct {
	Reader   io.ReadSeeker
	Closer   io.Closer
	Cancel   context.CancelFunc
	Format   StreamFormat
	Duration time.Duration
	Cached   bool
	// WaitComplete ensures all bytes are written when a container requires full-file box scanning (M4A).
	WaitComplete func(context.Context) error
}

// Service coordinates YouTube / YouTube Music metadata resolution, thumbnail fetching,
// audio stream retrieval, and session-scoped temporary caching.
type Service struct {
	cache    *SessionCache
	metaHTTP *http.Client
	dlHTTP   *http.Client
}

// NewService creates a new YouTube / YouTube Music streaming service.
func NewService() *Service {
	transport := &http.Transport{
		MaxIdleConns:        16,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &Service{
		cache: NewSessionCache(),
		metaHTTP: &http.Client{
			Transport: transport,
			Timeout:   metadataTimeout,
		},
		dlHTTP: &http.Client{
			Transport: transport,
			// No total request timeout for streaming downloads; governed by context.
		},
	}
}

// ClearCache removes all session cached files and aborts in-flight stream writes.
func (s *Service) ClearCache() {
	s.cache.Clear()
}

// Close releases all temporary files and removes the session temp directory.
func (s *Service) Close() {
	s.cache.Close()
}

func (s *Service) newClient(forDownload bool) *yt.Client {
	hc := s.metaHTTP
	if forDownload {
		hc = s.dlHTTP
	}
	return &yt.Client{
		HTTPClient:  hc,
		ChunkSize:   streamChunkSize,
		MaxRoutines: 4,
	}
}

func (s *Service) getVideo(ctx context.Context, videoID string, forDownload bool) (*yt.Video, *yt.Client, error) {
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	// kkdai/youtube/v2 v2.12.0 uses VisionOSClient by default (direct streams without PO token)
	// and handles age/embed fallbacks internally on private client copies without mutating globals.
	c := s.newClient(forDownload)
	video, err := c.GetVideoContext(ctx, videoID)
	if err != nil {
		return nil, nil, err
	}
	if video == nil {
		return nil, nil, errors.New("empty YouTube video response")
	}
	return video, c, nil
}

// ResolveURL resolves a YouTube or YouTube Music video or playlist URL into queue tracks.
// When a /watch?v=ID&list=PL... link is provided, startVideoID indicates which track to play first.
func (s *Service) ResolveURL(ctx context.Context, rawURL string) (tracks []TrackMeta, startVideoID string, err error) {
	parsed, err := ParseURL(rawURL)
	if err != nil {
		return nil, "", err
	}

	if parsed.Kind == KindPlaylist {
		pl, plErr := s.fetchPlaylist(ctx, parsed.PlaylistID)
		if plErr == nil && pl != nil && len(pl.Videos) > 0 {
			album := strings.TrimSpace(pl.Title)
			tracks = make([]TrackMeta, 0, len(pl.Videos))
			for _, entry := range pl.Videos {
				if entry == nil || strings.TrimSpace(entry.ID) == "" {
					continue
				}
				title := strings.TrimSpace(entry.Title)
				if title == "" || title == "[Deleted video]" || title == "[Private video]" {
					continue
				}
				tracks = append(tracks, TrackMeta{
					VideoID:   entry.ID,
					Title:     title,
					Artist:    CleanArtistName(entry.Author),
					Album:     album,
					Duration:  entry.Duration,
					SourceURL: CanonicalVideoURL(entry.ID),
					ThumbURL:  bestThumbnailURL(entry.ID, entry.Thumbnails),
				})
			}
			if len(tracks) > 0 {
				return tracks, parsed.VideoID, nil
			}
		}
		// If the URL had both v= and list=, fall back gracefully to the single video.
		if parsed.VideoID == "" {
			if plErr != nil {
				return nil, "", fmt.Errorf("failed to load YouTube playlist: %w", plErr)
			}
			return nil, "", errors.New("YouTube playlist has no playable tracks")
		}
	}

	video, _, err := s.getVideo(ctx, parsed.VideoID, false)
	if err != nil {
		return nil, "", fmt.Errorf("failed to load YouTube track: %w", err)
	}
	if video.IsLiveNow {
		return nil, "", errors.New("live streams are not supported")
	}

	title := strings.TrimSpace(video.Title)
	if title == "" {
		title = video.ID
	}
	tracks = []TrackMeta{{
		VideoID:   video.ID,
		Title:     title,
		Artist:    CleanArtistName(video.Author),
		Duration:  video.Duration,
		SourceURL: CanonicalVideoURL(video.ID),
		ThumbURL:  bestThumbnailURL(video.ID, video.Thumbnails),
	}}
	return tracks, video.ID, nil
}

func (s *Service) fetchPlaylist(ctx context.Context, playlistID string) (*yt.Playlist, error) {
	// kkdai/youtube/v2 automatically uses a private AndroidClient copy for playlist browse.
	c := s.newClient(false)
	return c.GetPlaylistContext(ctx, playlistID)
}

// OpenAudioStream opens a YouTube audio track for playback, reusing the session cache if
// already downloaded or starting a progressive temp-file stream (WebM/Opus preferred, M4A/AAC fallback).
func (s *Service) OpenAudioStream(ctx context.Context, videoID string) (*ResolvedStream, error) {
	if f, format, dur, ok := s.cache.OpenCached(videoID); ok {
		return &ResolvedStream{
			Reader:   f,
			Closer:   f,
			Cancel:   func() {},
			Format:   format,
			Duration: dur,
			Cached:   true,
		}, nil
	}

	video, client, err := s.getVideo(ctx, videoID, true)
	if err != nil {
		return nil, fmt.Errorf("resolve YouTube audio: %w", err)
	}
	if video.IsLiveNow {
		return nil, errors.New("live streams are not supported")
	}

	candidates := selectAudioCandidates(video.Formats)
	if len(candidates) == 0 {
		return nil, errors.New("no supported WebM/Opus or M4A/AAC audio stream found")
	}

	var lastErr error
	for _, cand := range candidates {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		// Use a dedicated cancelable download context decoupled from any short caller deadline.
		dlCtx, dlCancel := context.WithCancel(context.Background())

		// Cancel dlCtx if caller's connect ctx cancels before GetStreamContext returns.
		stopWatch := context.AfterFunc(ctx, dlCancel)
		stream, size, err := client.GetStreamContext(dlCtx, video, &cand.format)
		stopWatch()

		if err != nil {
			dlCancel()
			lastErr = err
			continue
		}

		if size <= 0 && cand.format.ContentLength > 0 {
			size = cand.format.ContentLength
		}

		pf, err := s.cache.StartProgressive(dlCtx, videoID, cand.kind, video.Duration, stream, size)
		if err != nil {
			dlCancel()
			lastErr = err
			continue
		}

		cancelFn := func() {
			dlCancel()
			pf.CancelDownload()
		}

		return &ResolvedStream{
			Reader:       pf,
			Closer:       pf,
			Cancel:       cancelFn,
			Format:       cand.kind,
			Duration:     video.Duration,
			Cached:       false,
			WaitComplete: pf.WaitComplete,
		}, nil
	}

	if lastErr == nil {
		lastErr = errors.New("unable to open YouTube audio stream")
	}
	return nil, fmt.Errorf("open YouTube audio stream: %w", lastErr)
}

type audioCandidate struct {
	format yt.Format
	kind   StreamFormat
	rank   int // lower is preferred
}

// selectAudioCandidates returns audio-only formats ordered with WebM/Opus first
// (fast progressive streaming) and M4A/AAC-LC second (reliable fallback), highest bitrate first within each codec.
func selectAudioCandidates(all yt.FormatList) []audioCandidate {
	audioOnly := all.Type("audio")
	out := make([]audioCandidate, 0, len(audioOnly))
	for _, f := range audioOnly {
		mime := strings.ToLower(f.MimeType)
		switch {
		case strings.Contains(mime, "audio/webm") && strings.Contains(mime, "opus"):
			out = append(out, audioCandidate{format: f, kind: FormatWebMOpus, rank: 0})
		case strings.Contains(mime, "audio/mp4") && (strings.Contains(mime, "mp4a.40.2") || strings.Contains(mime, "mp4a")):
			// Exclude HE-AAC (mp4a.40.5 / mp4a.40.29) since go-aac targets AAC-LC.
			if strings.Contains(mime, "mp4a.40.5") || strings.Contains(mime, "mp4a.40.29") {
				continue
			}
			out = append(out, audioCandidate{format: f, kind: FormatM4AAAC, rank: 1})
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].rank != out[j].rank {
			return out[i].rank < out[j].rank
		}
		bi := effectiveBitrate(out[i].format)
		bj := effectiveBitrate(out[j].format)
		return bi > bj
	})
	return out
}

func effectiveBitrate(f yt.Format) int {
	if f.AverageBitrate > 0 {
		return f.AverageBitrate
	}
	return f.Bitrate
}

func bestThumbnailURL(videoID string, thumbs yt.Thumbnails) string {
	var bestURL string
	var bestArea uint
	for _, t := range thumbs {
		if strings.TrimSpace(t.URL) == "" {
			continue
		}
		area := t.Width * t.Height
		if area >= bestArea || bestURL == "" {
			bestArea = area
			bestURL = t.URL
		}
	}
	if bestURL != "" {
		return bestURL
	}
	if videoID != "" {
		return fmt.Sprintf("https://i.ytimg.com/vi/%s/hqdefault.jpg", videoID)
	}
	return ""
}

// FetchThumbnail downloads and decodes a YouTube thumbnail (JPEG, PNG, or WebP) into an image.Image.
func (s *Service) FetchThumbnail(ctx context.Context, videoID, thumbURL string) (image.Image, string, error) {
	candidates := make([]string, 0, 2)
	if strings.TrimSpace(thumbURL) != "" {
		candidates = append(candidates, thumbURL)
	}
	if videoID != "" {
		fallback := fmt.Sprintf("https://i.ytimg.com/vi/%s/hqdefault.jpg", videoID)
		if fallback != thumbURL {
			candidates = append(candidates, fallback)
		}
	}

	for _, u := range candidates {
		reqCtx, cancel := context.WithTimeout(ctx, thumbnailTimeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")

		resp, err := s.metaHTTP.Do(req)
		if err != nil {
			cancel()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			continue
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxThumbBytes))
		_ = resp.Body.Close()
		cancel()
		if err != nil || len(data) == 0 {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil || img == nil {
			continue
		}
		sum := sha256.Sum256(data)
		return img, "yt:" + hex.EncodeToString(sum[:12]), nil
	}

	return nil, "", errors.New("could not load YouTube thumbnail")
}
