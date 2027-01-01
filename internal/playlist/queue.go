package playlist

import (
	"image"
	"image/color"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"melos/internal/audio"
)

// RepeatMode controls queue repeat behavior.
type RepeatMode int

const (
	RepeatOff RepeatMode = iota
	RepeatAll
	RepeatOne
)

// TrackSource identifies where a track's audio stream originates.
type TrackSource int

const (
	SourceLocal TrackSource = iota
	SourceYouTube
)

// Track represents a single item in the playback queue.
type Track struct {
	ID          int
	Source      TrackSource
	Path        string
	VideoID     string
	SourceURL   string
	ThumbURL    string
	Title       string
	Artist      string
	Album       string
	Duration    time.Duration
	ThumbImage  image.Image
	CoverImage  image.Image
	AccentColor color.NRGBA
	HasAccent   bool
	MetaLoaded  bool
}

// IsRemote reports whether the track is streamed from an online source (YouTube / YouTube Music).
func (t *Track) IsRemote() bool {
	return t != nil && t.Source == SourceYouTube
}

// RemoteTrackInput holds initial metadata for a YouTube / YouTube Music track being queued.
type RemoteTrackInput struct {
	VideoID   string
	SourceURL string
	ThumbURL  string
	Title     string
	Artist    string
	Album     string
	Duration  time.Duration
}

// Queue manages the list of tracks, search filtering, repeat, and shuffle order.
type Queue struct {
	mu           sync.RWMutex
	nextID       int
	tracks       []*Track
	currentIndex int // index in tracks, -1 if none

	repeat     RepeatMode
	shuffle    bool
	shuffleOrd []int // permutation of indices in tracks
	shufflePos int   // cursor inside shuffleOrd
	rng        *rand.Rand
}

// NewQueue constructs an empty playback queue.
func NewQueue() *Queue {
	return &Queue{
		currentIndex: -1,
		rng:          rand.New(rand.NewSource(time.Now().UnixNano())),
	}
}

// CollectAudioPaths expands file and directory paths into a sorted list of supported audio files.
func CollectAudioPaths(inputs []string) []string {
	seen := make(map[string]struct{})
	var result []string

	for _, p := range inputs {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if audio.IsSupportedAudio(p) {
				abs := cleanAbs(p)
				if _, ok := seen[abs]; !ok {
					seen[abs] = struct{}{}
					result = append(result, abs)
				}
			}
			continue
		}

		var dirFiles []string
		_ = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				// Skip hidden directories
				if path != p && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if audio.IsSupportedAudio(path) {
				abs := cleanAbs(path)
				if _, ok := seen[abs]; !ok {
					seen[abs] = struct{}{}
					dirFiles = append(dirFiles, abs)
				}
			}
			return nil
		})
		sort.Strings(dirFiles)
		result = append(result, dirFiles...)
	}

	return result
}

func cleanAbs(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

// AddPaths appends tracks for the given audio file paths with fast initial fallback metadata.
// Returns the newly added tracks so callers can enrich metadata asynchronously.
func (q *Queue) AddPaths(paths []string) []*Track {
	q.mu.Lock()
	defer q.mu.Unlock()

	added := make([]*Track, 0, len(paths))
	for _, p := range paths {
		if !audio.IsSupportedAudio(p) {
			continue
		}
		q.nextID++
		base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		t := &Track{
			ID:     q.nextID,
			Path:   p,
			Title:  base,
			Artist: "Unknown Artist",
		}
		q.tracks = append(q.tracks, t)
		added = append(added, t)
	}

	if q.shuffle && len(added) > 0 {
		q.rebuildShuffleLocked()
	}
	return added
}

// AddRemoteTracks appends YouTube / YouTube Music tracks to the playback queue.
// Returns the newly added tracks so callers can load thumbnails and dynamic accent colors asynchronously.
func (q *Queue) AddRemoteTracks(items []RemoteTrackInput) []*Track {
	q.mu.Lock()
	defer q.mu.Unlock()

	added := make([]*Track, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.VideoID) == "" {
			continue
		}
		q.nextID++
		title := strings.TrimSpace(it.Title)
		if title == "" {
			title = it.VideoID
		}
		artist := strings.TrimSpace(it.Artist)
		if artist == "" {
			artist = "Unknown Artist"
		}
		t := &Track{
			ID:        q.nextID,
			Source:    SourceYouTube,
			VideoID:   it.VideoID,
			SourceURL: it.SourceURL,
			ThumbURL:  it.ThumbURL,
			Title:     title,
			Artist:    artist,
			Album:     it.Album,
			Duration:  it.Duration,
		}
		q.tracks = append(q.tracks, t)
		added = append(added, t)
	}

	if q.shuffle && len(added) > 0 {
		q.rebuildShuffleLocked()
	}
	return added
}

// IndexByID returns the current queue index of the track with the given ID, or -1 if absent.
func (q *Queue) IndexByID(id int) int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	for i, t := range q.tracks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

// UpdateTrackMetadata applies enriched metadata, processed artwork, and cover accent color to a track by ID.
func (q *Queue) UpdateTrackMetadata(id int, title, artist, album string, dur time.Duration, thumb, cover image.Image, accent color.NRGBA, hasAccent bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	for _, t := range q.tracks {
		if t.ID == id {
			if title != "" {
				t.Title = title
			}
			if artist != "" {
				t.Artist = artist
			}
			t.Album = album
			if dur > 0 {
				t.Duration = dur
			}
			t.ThumbImage = thumb
			t.CoverImage = cover
			t.AccentColor = accent
			t.HasAccent = hasAccent
			t.MetaLoaded = true
			return true
		}
	}
	return false
}

// SetTrackDuration updates a track's duration if it wasn't known yet.
func (q *Queue) SetTrackDuration(id int, dur time.Duration) {
	if dur <= 0 {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range q.tracks {
		if t.ID == id {
			t.Duration = dur
			return
		}
	}
}

// Len returns the total number of tracks in the queue.
func (q *Queue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return len(q.tracks)
}

// Current returns the currently active track and its index, or (nil, -1).
func (q *Queue) Current() (*Track, int) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if q.currentIndex < 0 || q.currentIndex >= len(q.tracks) {
		return nil, -1
	}
	cp := *q.tracks[q.currentIndex]
	return &cp, q.currentIndex
}

// TrackAt returns a copy of the track at index idx.
func (q *Queue) TrackAt(idx int) *Track {
	q.mu.RLock()
	defer q.mu.RUnlock()
	if idx < 0 || idx >= len(q.tracks) {
		return nil
	}
	cp := *q.tracks[idx]
	return &cp
}

// SetCurrent selects the track at index idx and aligns shuffle state.
func (q *Queue) SetCurrent(idx int) *Track {
	q.mu.Lock()
	defer q.mu.Unlock()
	if idx < 0 || idx >= len(q.tracks) {
		return nil
	}
	q.currentIndex = idx
	if q.shuffle {
		q.syncShuffleCursorLocked()
	}
	cp := *q.tracks[idx]
	return &cp
}

// FilteredIndices returns track indices matching query (case-insensitive against title, artist, album).
func (q *Queue) FilteredIndices(query string) []int {
	q.mu.RLock()
	defer q.mu.RUnlock()

	needle := strings.ToLower(strings.TrimSpace(query))
	out := make([]int, 0, len(q.tracks))
	for i, t := range q.tracks {
		if needle == "" ||
			strings.Contains(strings.ToLower(t.Title), needle) ||
			strings.Contains(strings.ToLower(t.Artist), needle) ||
			strings.Contains(strings.ToLower(t.Album), needle) {
			out = append(out, i)
		}
	}
	return out
}

// RemoveAt deletes the track at idx. Returns whether the removed track was the active one.
func (q *Queue) RemoveAt(idx int) (removedActive bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if idx < 0 || idx >= len(q.tracks) {
		return false
	}

	q.tracks = append(q.tracks[:idx], q.tracks[idx+1:]...)

	if len(q.tracks) == 0 {
		q.currentIndex = -1
		q.shuffleOrd = nil
		q.shufflePos = 0
		return true
	}

	if idx == q.currentIndex {
		removedActive = true
		if q.currentIndex >= len(q.tracks) {
			q.currentIndex = len(q.tracks) - 1
		}
	} else if idx < q.currentIndex {
		q.currentIndex--
	}

	if q.shuffle {
		q.rebuildShuffleLocked()
	}
	return removedActive
}

// Clear empties the entire queue.
func (q *Queue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = nil
	q.currentIndex = -1
	q.shuffleOrd = nil
	q.shufflePos = 0
}

// Repeat returns the current repeat mode.
func (q *Queue) Repeat() RepeatMode {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.repeat
}

// CycleRepeat cycles Off -> RepeatAll -> RepeatOne -> Off.
func (q *Queue) CycleRepeat() RepeatMode {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.repeat = (q.repeat + 1) % 3
	return q.repeat
}

// Shuffle reports whether shuffle is enabled.
func (q *Queue) Shuffle() bool {
	q.mu.RLock()
	defer q.mu.RUnlock()
	return q.shuffle
}

// ToggleShuffle flips shuffle mode and returns the new state.
func (q *Queue) ToggleShuffle() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.shuffle = !q.shuffle
	if q.shuffle {
		q.rebuildShuffleLocked()
	} else {
		q.shuffleOrd = nil
		q.shufflePos = 0
	}
	return q.shuffle
}

// Next advances to the next track according to shuffle and repeat modes.
// If auto is true, RepeatOne replays the current track and RepeatOff stops at the end.
func (q *Queue) Next(auto bool) (*Track, int) {
	q.mu.Lock()
	defer q.mu.Unlock()

	n := len(q.tracks)
	if n == 0 {
		return nil, -1
	}

	if q.currentIndex < 0 {
		q.currentIndex = 0
		if q.shuffle {
			q.rebuildShuffleLocked()
		}
		cp := *q.tracks[0]
		return &cp, 0
	}

	if auto && q.repeat == RepeatOne {
		cp := *q.tracks[q.currentIndex]
		return &cp, q.currentIndex
	}

	if q.shuffle {
		if len(q.shuffleOrd) != n {
			q.rebuildShuffleLocked()
		}
		nextPos := q.shufflePos + 1
		if nextPos >= n {
			if auto && q.repeat == RepeatOff {
				return nil, -1
			}
			q.rebuildShuffleLocked()
			nextPos = 0
			if n > 1 && q.shuffleOrd[0] == q.currentIndex {
				nextPos = 1
			}
		}
		q.shufflePos = nextPos
		q.currentIndex = q.shuffleOrd[q.shufflePos]
		cp := *q.tracks[q.currentIndex]
		return &cp, q.currentIndex
	}

	nextIdx := q.currentIndex + 1
	if nextIdx >= n {
		if auto && q.repeat == RepeatOff {
			return nil, -1
		}
		nextIdx = 0
	}
	q.currentIndex = nextIdx
	cp := *q.tracks[q.currentIndex]
	return &cp, q.currentIndex
}

// Previous moves to the previous track in the queue or shuffle order.
func (q *Queue) Previous() (*Track, int) {
	q.mu.Lock()
	defer q.mu.Unlock()

	n := len(q.tracks)
	if n == 0 {
		return nil, -1
	}

	if q.currentIndex < 0 {
		q.currentIndex = 0
		cp := *q.tracks[0]
		return &cp, 0
	}

	if q.shuffle {
		if len(q.shuffleOrd) != n {
			q.rebuildShuffleLocked()
		}
		prevPos := q.shufflePos - 1
		if prevPos < 0 {
			prevPos = n - 1
		}
		q.shufflePos = prevPos
		q.currentIndex = q.shuffleOrd[q.shufflePos]
		cp := *q.tracks[q.currentIndex]
		return &cp, q.currentIndex
	}

	prevIdx := q.currentIndex - 1
	if prevIdx < 0 {
		prevIdx = n - 1
	}
	q.currentIndex = prevIdx
	cp := *q.tracks[q.currentIndex]
	return &cp, q.currentIndex
}

func (q *Queue) rebuildShuffleLocked() {
	n := len(q.tracks)
	if n == 0 {
		q.shuffleOrd = nil
		q.shufflePos = 0
		return
	}
	ord := make([]int, n)
	for i := 0; i < n; i++ {
		ord[i] = i
	}
	q.rng.Shuffle(n, func(i, j int) {
		ord[i], ord[j] = ord[j], ord[i]
	})
	// Keep current track at index 0 so toggling shuffle does not disrupt order.
	if q.currentIndex >= 0 && q.currentIndex < n {
		for i, v := range ord {
			if v == q.currentIndex {
				ord[0], ord[i] = ord[i], ord[0]
				break
			}
		}
		q.shufflePos = 0
	} else {
		q.shufflePos = 0
	}
	q.shuffleOrd = ord
}

func (q *Queue) syncShuffleCursorLocked() {
	for i, v := range q.shuffleOrd {
		if v == q.currentIndex {
			q.shufflePos = i
			return
		}
	}
	q.rebuildShuffleLocked()
}
