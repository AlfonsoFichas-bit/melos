package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

const (
	maxCachedTracks = 24
	maxCacheBytes   = 256 * 1024 * 1024 // 256 MB session cap
)

// StreamFormat identifies the container/codec of a YouTube audio stream.
type StreamFormat int

const (
	FormatWebMOpus StreamFormat = iota
	FormatM4AAAC
)

type cacheEntry struct {
	videoID  string
	filePath string
	format   StreamFormat
	duration time.Duration
	size     int64
	lastUsed time.Time
	complete bool
}

// SessionCache stores downloaded YouTube audio streams in an OS temporary folder
// for the lifetime of the Melos session, enabling progressive playback, seeking,
// and instant replay without leaving files behind on exit.
type SessionCache struct {
	mu      sync.Mutex
	dir     string
	closed  bool
	entries map[string]*cacheEntry
	active  map[*ProgressiveFile]struct{}
}

// NewSessionCache creates a lazy session cache (the temp folder is created on first stream).
func NewSessionCache() *SessionCache {
	return &SessionCache{
		entries: make(map[string]*cacheEntry),
		active:  make(map[*ProgressiveFile]struct{}),
	}
}

func (c *SessionCache) ensureDirLocked() (string, error) {
	if c.closed {
		return "", errors.New("youtube cache is closed")
	}
	if c.dir != "" {
		return c.dir, nil
	}
	dir, err := os.MkdirTemp("", "melos-yt-*")
	if err != nil {
		return "", fmt.Errorf("create temp cache dir: %w", err)
	}
	c.dir = dir
	return dir, nil
}

// OpenCached returns a ready-to-seek reader if videoID was already downloaded completely in this session.
func (c *SessionCache) OpenCached(videoID string) (*os.File, StreamFormat, time.Duration, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil, 0, 0, false
	}
	ent, ok := c.entries[videoID]
	if !ok || !ent.complete {
		return nil, 0, 0, false
	}
	f, err := os.Open(ent.filePath)
	if err != nil {
		delete(c.entries, videoID)
		return nil, 0, 0, false
	}
	ent.lastUsed = time.Now()
	return f, ent.format, ent.duration, true
}

// StartProgressive creates a temporary file and streams src into it in the background,
// returning a seekable ProgressiveFile that can be decoded immediately as chunks arrive.
func (c *SessionCache) StartProgressive(
	ctx context.Context,
	videoID string,
	format StreamFormat,
	duration time.Duration,
	src io.ReadCloser,
	totalSize int64,
) (*ProgressiveFile, error) {
	c.mu.Lock()
	dir, err := c.ensureDirLocked()
	if err != nil {
		c.mu.Unlock()
		_ = src.Close()
		return nil, err
	}
	c.mu.Unlock()

	ext := ".webm"
	if format == FormatM4AAAC {
		ext = ".m4a"
	}

	wf, err := os.CreateTemp(dir, "track-*"+ext)
	if err != nil {
		_ = src.Close()
		return nil, fmt.Errorf("create temp stream file: %w", err)
	}
	filePath := wf.Name()

	rf, err := os.Open(filePath)
	if err != nil {
		_ = wf.Close()
		_ = os.Remove(filePath)
		_ = src.Close()
		return nil, fmt.Errorf("open temp stream reader: %w", err)
	}

	dlCtx, cancel := context.WithCancel(ctx)
	pf := &ProgressiveFile{
		cache:     c,
		videoID:   videoID,
		filePath:  filePath,
		format:    format,
		duration:  duration,
		totalSize: totalSize,
		rf:        rf,
		wf:        wf,
		src:       src,
		ctx:       dlCtx,
		cancel:    cancel,
		dlDone:    make(chan struct{}),
	}
	pf.cond = sync.NewCond(&pf.mu)

	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		cancel()
		_ = src.Close()
		_ = wf.Close()
		_ = rf.Close()
		_ = os.Remove(filePath)
		return nil, errors.New("youtube cache is closed")
	}
	c.active[pf] = struct{}{}
	c.mu.Unlock()

	go pf.pump()
	return pf, nil
}

func (c *SessionCache) onProgressiveComplete(videoID, filePath string, format StreamFormat, duration time.Duration, size int64) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		_ = os.Remove(filePath)
		return
	}
	if prev, ok := c.entries[videoID]; ok && prev.filePath != filePath {
		_ = os.Remove(prev.filePath)
	}
	c.entries[videoID] = &cacheEntry{
		videoID:  videoID,
		filePath: filePath,
		format:   format,
		duration: duration,
		size:     size,
		lastUsed: time.Now(),
		complete: true,
	}
	c.evictLocked(videoID)
}

func (c *SessionCache) unregisterActive(pf *ProgressiveFile) {
	c.mu.Lock()
	delete(c.active, pf)
	c.mu.Unlock()
}

func (c *SessionCache) evictLocked(keepVideoID string) {
	if len(c.entries) <= maxCachedTracks {
		var total int64
		for _, e := range c.entries {
			total += e.size
		}
		if total <= maxCacheBytes {
			return
		}
	}

	list := make([]*cacheEntry, 0, len(c.entries))
	var totalBytes int64
	for _, e := range c.entries {
		list = append(list, e)
		totalBytes += e.size
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].lastUsed.Before(list[j].lastUsed)
	})

	for _, e := range list {
		if len(c.entries) <= maxCachedTracks && totalBytes <= maxCacheBytes {
			break
		}
		if e.videoID == keepVideoID {
			continue
		}
		if c.isPathInUseLocked(e.filePath) {
			continue
		}
		_ = os.Remove(e.filePath)
		delete(c.entries, e.videoID)
		totalBytes -= e.size
	}
}

func (c *SessionCache) isPathInUseLocked(path string) bool {
	for pf := range c.active {
		if pf.filePath == path {
			return true
		}
	}
	return false
}

// Clear stops active downloads and removes all cached session files while keeping the cache usable.
func (c *SessionCache) Clear() {
	c.mu.Lock()
	actives := make([]*ProgressiveFile, 0, len(c.active))
	for pf := range c.active {
		actives = append(actives, pf)
	}
	entries := c.entries
	c.entries = make(map[string]*cacheEntry)
	c.mu.Unlock()

	for _, pf := range actives {
		_ = pf.Close()
	}
	for _, e := range entries {
		_ = os.Remove(e.filePath)
	}
}

// Close cancels all active downloads and removes the entire temporary cache directory.
func (c *SessionCache) Close() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	dir := c.dir
	actives := make([]*ProgressiveFile, 0, len(c.active))
	for pf := range c.active {
		actives = append(actives, pf)
	}
	c.entries = make(map[string]*cacheEntry)
	c.mu.Unlock()

	for _, pf := range actives {
		_ = pf.Close()
	}

	if dir != "" {
		// Clean up any leftover files and remove the temp directory itself.
		if items, err := os.ReadDir(dir); err == nil {
			for _, it := range items {
				_ = os.Remove(filepath.Join(dir, it.Name()))
			}
		}
		_ = os.RemoveAll(dir)
	}
}

// ProgressiveFile implements io.ReadSeeker and io.Closer over a temporary file
// being progressively written from a network stream.
type ProgressiveFile struct {
	cache    *SessionCache
	videoID  string
	filePath string
	format   StreamFormat
	duration time.Duration

	rf     *os.File
	wf     *os.File
	src    io.ReadCloser
	ctx    context.Context
	cancel context.CancelFunc
	dlDone chan struct{}

	mu        sync.Mutex
	cond      *sync.Cond
	written   int64
	totalSize int64
	readPos   int64
	done      bool
	closed    bool
	dlErr     error
	saved     bool
}

// CancelDownload aborts the background HTTP download and wakes any blocked Read/Seek call.
func (p *ProgressiveFile) CancelDownload() {
	p.cancel()
	p.mu.Lock()
	if !p.done && p.dlErr == nil {
		p.dlErr = context.Canceled
	}
	p.cond.Broadcast()
	p.mu.Unlock()
}

func (p *ProgressiveFile) pump() {
	defer close(p.dlDone)

	buf := make([]byte, 32*1024)
	var finalErr error
	for {
		if p.ctx.Err() != nil {
			finalErr = p.ctx.Err()
			break
		}
		n, rerr := p.src.Read(buf)
		if n > 0 {
			wn, werr := p.wf.Write(buf[:n])
			if wn > 0 {
				p.mu.Lock()
				p.written += int64(wn)
				p.cond.Broadcast()
				p.mu.Unlock()
			}
			if werr != nil {
				finalErr = werr
				break
			}
		}
		if rerr != nil {
			if !errors.Is(rerr, io.EOF) {
				finalErr = rerr
			}
			break
		}
	}

	// Close network stream and write file handle BEFORE registering as cached
	// so Windows never sees an open writer handle during eviction or cleanup.
	_ = p.src.Close()
	_ = p.wf.Close()
	p.finishDownload(finalErr)
}

func (p *ProgressiveFile) finishDownload(err error) {
	p.mu.Lock()
	p.done = true
	if err != nil {
		if p.dlErr == nil {
			p.dlErr = err
		}
	} else {
		p.totalSize = p.written
		if !p.closed && p.written > 0 {
			p.saved = true
		}
	}
	written := p.written
	saved := p.saved
	p.cond.Broadcast()
	p.mu.Unlock()

	if saved && p.cache != nil {
		p.cache.onProgressiveComplete(p.videoID, p.filePath, p.format, p.duration, written)
	}
}

// AvailableBytes returns the number of bytes currently flushed to disk and whether
// the background download has finished. Used by streaming decoders to avoid blocking
// UI seeks on unbuffered network data.
func (p *ProgressiveFile) AvailableBytes() (written int64, done bool) {
	p.mu.Lock()
	written = p.written
	done = p.done
	p.mu.Unlock()
	return written, done
}

// WaitComplete blocks until the entire file has been downloaded or ctx is canceled.
func (p *ProgressiveFile) WaitComplete(ctx context.Context) error {
	doneWait := make(chan struct{})
	defer close(doneWait)

	go func() {
		select {
		case <-ctx.Done():
			p.mu.Lock()
			p.cond.Broadcast()
			p.mu.Unlock()
		case <-doneWait:
		}
	}()

	p.mu.Lock()
	defer p.mu.Unlock()
	for !p.done && !p.closed && ctx.Err() == nil {
		p.cond.Wait()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if p.closed {
		return context.Canceled
	}
	return p.dlErr
}

// Read reads from the current logical offset, blocking cleanly if data is still arriving.
func (p *ProgressiveFile) Read(dst []byte) (int, error) {
	if len(dst) == 0 {
		return 0, nil
	}

	p.mu.Lock()
	for {
		if p.closed {
			p.mu.Unlock()
			return 0, io.EOF
		}
		if p.readPos < p.written {
			avail := p.written - p.readPos
			toRead := int64(len(dst))
			if toRead > avail {
				toRead = avail
			}
			off := p.readPos
			rf := p.rf
			p.mu.Unlock()

			n, err := rf.ReadAt(dst[:toRead], off)
			if n > 0 {
				p.mu.Lock()
				p.readPos += int64(n)
				p.mu.Unlock()
			}
			if errors.Is(err, io.EOF) && n > 0 {
				return n, nil
			}
			return n, err
		}
		if p.done {
			err := p.dlErr
			p.mu.Unlock()
			if err != nil {
				return 0, err
			}
			return 0, io.EOF
		}
		if p.ctx.Err() != nil {
			err := p.ctx.Err()
			p.mu.Unlock()
			return 0, err
		}
		p.cond.Wait()
	}
}

// Seek moves the logical read cursor. SeekEnd uses the known ContentLength when available
// or waits for download completion if unknown.
func (p *ProgressiveFile) Seek(offset int64, whence int) (int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.closed {
		return 0, errors.New("stream closed")
	}

	var base int64
	switch whence {
	case io.SeekStart:
		base = 0
	case io.SeekCurrent:
		base = p.readPos
	case io.SeekEnd:
		for !p.done && p.totalSize <= 0 && !p.closed && p.ctx.Err() == nil {
			p.cond.Wait()
		}
		if p.closed {
			return 0, errors.New("stream closed")
		}
		if p.ctx.Err() != nil {
			return 0, p.ctx.Err()
		}
		if p.done {
			base = p.written
		} else {
			base = p.totalSize
		}
	default:
		return 0, fmt.Errorf("invalid seek whence: %d", whence)
	}

	target := base + offset
	if target < 0 {
		return 0, errors.New("negative seek position")
	}
	p.readPos = target
	return p.readPos, nil
}

// Close releases the reader handle, aborts any unfinished download, and removes partial files.
func (p *ProgressiveFile) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	wasComplete := p.done && p.dlErr == nil && p.saved
	p.cond.Broadcast()
	p.mu.Unlock()

	if !wasComplete {
		// Abort incomplete download so the writer goroutine exits promptly.
		p.cancel()
		_ = p.src.Close()
	}
	// Always wait briefly for pump() to close wf before returning/removing (important on Windows).
	select {
	case <-p.dlDone:
	case <-time.After(1500 * time.Millisecond):
	}

	err := p.rf.Close()

	if p.cache != nil {
		p.cache.unregisterActive(p)
	}
	if !wasComplete {
		_ = os.Remove(p.filePath)
	}
	return err
}
