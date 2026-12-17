package media

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"pocketmedia/internal/library"
)

// Playback modes and statuses used by the API.
const (
	ModeDirect      = "direct"
	ModeRemux       = "remux"
	ModeUnsupported = "unsupported"

	StatusReady     = "ready"
	StatusIdle      = "idle"
	StatusPreparing = "preparing"
	StatusFailed    = "failed"
)

// Config is the media part of the user configuration.
type Config struct {
	Remux      bool
	Thumbnails bool
	CacheMaxGB int
}

// Playback is the JSON contract of GET /api/media/{id}/playback.
type Playback struct {
	Mode     string   `json:"mode"`
	Status   string   `json:"status"`
	Progress *float64 `json:"progress,omitempty"`
	ETA      *int     `json:"etaSeconds,omitempty"`
	URL      string   `json:"url,omitempty"`
	Type     string   `json:"type,omitempty"`
	Reason   string   `json:"reason,omitempty"`
}

type jobState struct {
	mediaID  string
	key      string
	source   string
	size     int64
	mtime    time.Time
	status   string
	progress float64 // -1 when unknown
	eta      int
	reason   string
	dest     string
	cancel   context.CancelFunc
	done     chan struct{}
}

// Manager owns remux jobs, thumbnails and the cache.
type Manager struct {
	cache    *Cache
	thumbDir string
	remuxDir string
	tmpDir   string
	tools    *Tools
	logger   *slog.Logger

	cfgMu sync.RWMutex
	cfg   Config

	jobsMu sync.Mutex
	jobs   map[string]*jobState

	rootCtx  context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	remuxSem chan struct{}
	thumbSem chan struct{}

	thumbMu    sync.Mutex
	thumbCalls map[string]*thumbCall

	diskFree func(string) (uint64, error)
}

// NewManager creates the cache directories and removes interrupted outputs.
func NewManager(cacheRoot, tmpDir string, tools *Tools, cfg Config, logger *slog.Logger) (*Manager, error) {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	for _, dir := range []string{
		cacheRoot,
		filepath.Join(cacheRoot, "thumbs"),
		filepath.Join(cacheRoot, "remux"),
		filepath.Join(cacheRoot, "meta"),
		filepath.Join(cacheRoot, "subs"),
		tmpDir,
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create cache directory %s: %w", dir, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cache := NewCache(cacheRoot, int64(cfg.CacheMaxGB)*1024*1024*1024, logger)
	cache.CleanupPartFiles()
	m := &Manager{
		cache:      cache,
		thumbDir:   filepath.Join(cacheRoot, "thumbs"),
		remuxDir:   filepath.Join(cacheRoot, "remux"),
		tmpDir:     tmpDir,
		tools:      tools,
		logger:     logger,
		cfg:        cfg,
		jobs:       map[string]*jobState{},
		rootCtx:    ctx,
		cancel:     cancel,
		remuxSem:   make(chan struct{}, 1),
		thumbSem:   make(chan struct{}, 2),
		thumbCalls: map[string]*thumbCall{},
		diskFree:   diskFree,
	}
	_ = cache.EvictFor(0)
	return m, nil
}

// Close cancels every running job and waits for its subprocess to exit.
func (m *Manager) Close() {
	m.cancel()
	m.wg.Wait()
}

// Cache returns the LRU cache manager.
func (m *Manager) Cache() *Cache { return m.cache }

// SetConfig applies media settings immediately where possible.
func (m *Manager) SetConfig(cfg Config) {
	m.cfgMu.Lock()
	m.cfg = cfg
	m.cfgMu.Unlock()
	m.cache.SetLimit(int64(cfg.CacheMaxGB) * 1024 * 1024 * 1024)
}

// Config returns the current media settings.
func (m *Manager) Config() Config {
	m.cfgMu.RLock()
	defer m.cfgMu.RUnlock()
	return m.cfg
}

// Tools returns the detected tool status.
func (m *Manager) Tools() ToolsStatus { return m.tools.Status() }

// SetTools replaces the tool status after a manual re-detection.
func (m *Manager) SetTools(status ToolsStatus) { m.tools.SetStatus(status) }

// RemuxAvailable reports whether MKV/TS can be prepared.
func (m *Manager) RemuxAvailable() bool {
	cfg := m.Config()
	return cfg.Remux && m.tools.Status().FFmpeg
}

// ThumbnailsAvailable reports whether thumbnails can be generated.
func (m *Manager) ThumbnailsAvailable() bool {
	cfg := m.Config()
	return cfg.Thumbnails && m.tools.Status().FFmpeg
}

func (m *Manager) remuxKey(item *library.Item) string {
	status := m.tools.Status()
	return RemuxKey(item.ID, item.Size, item.MTime, status.FFmpegVersion)
}

// RemuxKey is the cache key from the V1 specification.
func RemuxKey(mediaID string, size int64, mtime time.Time, ffmpegVersion string) string {
	h := sha256.New()
	for _, part := range []string{
		mediaID,
		strconv.FormatInt(size, 10),
		strconv.FormatInt(mtime.Unix(), 10),
		ffmpegVersion,
		remuxArgsFingerprint,
	} {
		h.Write([]byte(part))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (m *Manager) remuxDest(key string) string {
	return filepath.Join(m.remuxDir, key+".mp4")
}

// Playback decides how an item can be played right now.
func (m *Manager) Playback(item *library.Item) Playback {
	switch item.Ext {
	case "mp4", "m4v", "mov":
		return Playback{Mode: ModeDirect, Status: StatusReady, URL: streamURL(item.ID, false), Type: "mp4"}
	case "webm":
		return Playback{Mode: ModeDirect, Status: StatusReady, URL: streamURL(item.ID, false), Type: "webm"}
	}
	if !isRemuxContainer(item.Ext) {
		return Playback{Mode: ModeUnsupported, Status: StatusFailed, Reason: "container_unsupported"}
	}
	cfg := m.Config()
	if !cfg.Remux {
		return Playback{Mode: ModeUnsupported, Status: StatusFailed, Reason: "remux_disabled"}
	}
	if !m.tools.Status().FFmpeg {
		return Playback{Mode: ModeUnsupported, Status: StatusFailed, Reason: "no_ffmpeg"}
	}
	key := m.remuxKey(item)
	dest := m.remuxDest(key)
	if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
		return Playback{Mode: ModeRemux, Status: StatusReady, URL: streamURL(item.ID, true), Type: "mp4"}
	}

	m.jobsMu.Lock()
	job := m.jobs[item.ID]
	if job != nil && job.key != key {
		job = nil
	}
	if job != nil {
		switch job.status {
		case StatusPreparing:
			out := Playback{Mode: ModeRemux, Status: StatusPreparing, Type: "mp4"}
			if job.progress >= 0 {
				p := job.progress
				out.Progress = &p
			}
			if job.eta > 0 {
				e := job.eta
				out.ETA = &e
			}
			m.jobsMu.Unlock()
			return out
		case StatusFailed:
			reason := job.reason
			m.jobsMu.Unlock()
			if unsupportedReason(reason) {
				return Playback{Mode: ModeUnsupported, Status: StatusFailed, Reason: reason}
			}
			return Playback{Mode: ModeRemux, Status: StatusFailed, Reason: reason, Type: "mp4"}
		case StatusReady:
			m.jobsMu.Unlock()
			if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
				return Playback{Mode: ModeRemux, Status: StatusReady, URL: streamURL(item.ID, true), Type: "mp4"}
			}
			m.jobsMu.Lock()
			if m.jobs[item.ID] == job {
				delete(m.jobs, item.ID)
			}
			m.jobsMu.Unlock()
			return Playback{Mode: ModeRemux, Status: StatusIdle, Type: "mp4"}
		}
	}
	m.jobsMu.Unlock()
	return Playback{Mode: ModeRemux, Status: StatusIdle, Type: "mp4"}
}

// Prepare queues a remux idempotently. It returns ready, preparing,
// unsupported or failed plus a reason.
func (m *Manager) Prepare(item *library.Item, sourcePath string) (status, reason string) {
	if !isRemuxContainer(item.Ext) {
		return ModeUnsupported, "container_unsupported"
	}
	cfg := m.Config()
	if !cfg.Remux {
		return ModeUnsupported, "remux_disabled"
	}
	tools := m.tools.Status()
	if !tools.FFmpeg {
		return ModeUnsupported, "no_ffmpeg"
	}
	key := RemuxKey(item.ID, item.Size, item.MTime, tools.FFmpegVersion)
	dest := m.remuxDest(key)
	if info, err := os.Stat(dest); err == nil && info.Size() > 0 {
		return StatusReady, ""
	}

	m.jobsMu.Lock()
	if old := m.jobs[item.ID]; old != nil {
		if old.key == key {
			switch old.status {
			case StatusPreparing:
				m.jobsMu.Unlock()
				return StatusPreparing, ""
			case StatusFailed:
				reason := old.reason
				m.jobsMu.Unlock()
				if unsupportedReason(reason) {
					return ModeUnsupported, reason
				}
				return StatusFailed, reason
			}
		} else if old.status == StatusPreparing {
			// The source changed since the job started; stop the stale one.
			old.cancel()
		}
	}
	ctx, cancel := context.WithCancel(m.rootCtx)
	job := &jobState{
		mediaID:  item.ID,
		key:      key,
		source:   sourcePath,
		size:     item.Size,
		mtime:    item.MTime,
		status:   StatusPreparing,
		progress: -1,
		dest:     dest,
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	m.jobs[item.ID] = job
	m.jobsMu.Unlock()

	m.wg.Add(1)
	go m.runRemux(ctx, job)
	return StatusPreparing, ""
}

func (m *Manager) runRemux(ctx context.Context, job *jobState) {
	defer m.wg.Done()
	defer close(job.done)
	defer job.cancel()

	select {
	case m.remuxSem <- struct{}{}:
		defer func() { <-m.remuxSem }()
	case <-ctx.Done():
		m.failJob(job, "cancelled")
		return
	}

	tools := m.tools.Status()
	if !tools.FFmpeg {
		m.failJob(job, "no_ffmpeg")
		return
	}

	start := time.Now()
	var duration time.Duration
	if tools.FFprobe {
		info, err := Probe(ctx, tools.FFprobePath, job.source, m.tmpDir)
		if err != nil {
			m.logger.Warn("ffprobe failed, refusing remux", "media", job.mediaID, "error", err)
			m.failJob(job, "probe_failed")
			return
		}
		duration = info.Duration
		if ok, reason := RemuxCompatible(info); !ok {
			m.failJob(job, reason)
			return
		}
	}

	need := job.size + job.size/10 + 32*1024*1024
	limit := m.cache.Limit()
	if need > limit {
		m.failJob(job, "cache_too_small")
		return
	}
	if err := m.cache.EvictFor(need); err != nil {
		m.failJob(job, "cache_full")
		return
	}
	if free, err := m.diskFree(m.remuxDir); err == nil {
		required := uint64(float64(job.size)*1.2) + 64*1024*1024
		if free < required {
			m.failJob(job, "disk_full")
			return
		}
	}

	part := job.dest + ".part"
	_ = os.Remove(part)
	args := remuxArgs(job.source, part)
	cmdCtx, cancelCmd := context.WithTimeout(ctx, 30*time.Minute)
	defer cancelCmd()
	cmd := exec.CommandContext(cmdCtx, tools.FFmpegPath, args...)
	hideWindow(cmd)
	cmd.Env = childEnv(m.tmpDir)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.failJob(job, "remux_failed")
		return
	}
	stderr := &tailBuffer{max: 8192}
	cmd.Stderr = stderr

	m.setJob(job, func(j *jobState) {
		j.status = StatusPreparing
		j.progress = -1
	})
	if err := cmd.Start(); err != nil {
		m.logger.Warn("ffmpeg failed to start", "media", job.mediaID, "error", err)
		m.failJob(job, "remux_failed")
		return
	}
	m.logger.Info("remux started", "media", job.mediaID, "size", job.size)

	var readWG sync.WaitGroup
	readWG.Add(1)
	go func() {
		defer readWG.Done()
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
		for scanner.Scan() {
			key, value, ok := strings.Cut(scanner.Text(), "=")
			if !ok {
				continue
			}
			switch key {
			case "out_time_us", "out_time_ms":
				us, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
				if err != nil || us < 0 {
					continue
				}
				if duration > 0 {
					progress := float64(time.Duration(us)*time.Microsecond) / float64(duration)
					if progress > 0.99 {
						progress = 0.99
					}
					eta := 0
					if progress > 0.02 {
						elapsed := time.Since(start)
						eta = int((elapsed.Seconds()/progress - elapsed.Seconds()) + 0.5)
						if eta < 0 {
							eta = 0
						}
					}
					m.setJob(job, func(j *jobState) {
						j.progress = progress
						j.eta = eta
					})
				}
			case "progress":
				if strings.TrimSpace(value) == "end" {
					m.setJob(job, func(j *jobState) { j.progress = 1 })
				}
			}
		}
	}()

	waitErr := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		readWG.Wait()
		waitErr <- err
	}()

	maxOut := job.size + job.size/10 + 64*1024*1024
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	tick := ticker.C
	ctxDone := ctx.Done()
	var failure string
	for {
		select {
		case err := <-waitErr:
			if failure != "" {
				_ = os.Remove(part)
				m.failJob(job, failure)
				return
			}
			if err != nil {
				reason := "remux_failed"
				if errors.Is(cmdCtx.Err(), context.DeadlineExceeded) {
					reason = "timeout"
				} else if errors.Is(ctx.Err(), context.Canceled) {
					reason = "cancelled"
				}
				m.logger.Warn("remux failed", "media", job.mediaID, "error", err, "stderr", stderr.String())
				_ = os.Remove(part)
				m.failJob(job, reason)
				return
			}
			m.finishJob(job, part, start, stderr)
			return
		case <-tick:
			if info, err := os.Stat(part); err == nil && info.Size() > maxOut {
				failure = "output_too_large"
				cancelCmd()
				tick = nil
				ctxDone = nil
			}
		case <-ctxDone:
			failure = "cancelled"
			cancelCmd()
			tick = nil
			ctxDone = nil
		}
	}
}

func (m *Manager) finishJob(job *jobState, part string, start time.Time, stderr *tailBuffer) {
	info, err := os.Stat(part)
	if err != nil || info.Size() <= 0 {
		_ = os.Remove(part)
		m.failJob(job, "remux_failed")
		return
	}
	if err := os.Rename(part, job.dest); err != nil {
		_ = os.Remove(part)
		m.logger.Warn("rename remux output failed", "media", job.mediaID, "error", err)
		m.failJob(job, "remux_failed")
		return
	}
	now := time.Now()
	_ = writeRemuxMeta(metaPathFor(job.dest), remuxMeta{
		Status:     StatusReady,
		Size:       info.Size(),
		CreatedAt:  now,
		LastUsedAt: now,
	})
	m.setJob(job, func(j *jobState) {
		j.status = StatusReady
		j.progress = 1
		j.eta = 0
		j.reason = ""
	})
	_ = m.cache.EvictFor(0)
	m.logger.Info("remux finished", "media", job.mediaID, "bytes", info.Size(), "elapsed", time.Since(start).Round(time.Millisecond).String())
	if stderr.Len() > 0 {
		m.logger.Debug("ffmpeg stderr", "media", job.mediaID, "output", stderr.String())
	}
}

func (m *Manager) failJob(job *jobState, reason string) {
	m.setJob(job, func(j *jobState) {
		j.status = StatusFailed
		j.progress = -1
		j.eta = 0
		j.reason = reason
	})
	m.logger.Warn("remux job failed", "media", job.mediaID, "reason", reason)
}

func (m *Manager) setJob(job *jobState, fn func(*jobState)) {
	m.jobsMu.Lock()
	defer m.jobsMu.Unlock()
	fn(job)
}

// RemuxPath returns a ready cache file for an item.
func (m *Manager) RemuxPath(item *library.Item) (string, bool) {
	if !isRemuxContainer(item.Ext) || !m.tools.Status().FFmpeg {
		return "", false
	}
	dest := m.remuxDest(m.remuxKey(item))
	info, err := os.Stat(dest)
	if err != nil || info.Size() <= 0 {
		return "", false
	}
	return dest, true
}

// Touch marks a remux cache file as recently used.
func (m *Manager) Touch(path string) { m.cache.Touch(path) }

// HasThumb reports whether a thumbnail is already cached.
func (m *Manager) HasThumb(item *library.Item) bool {
	_, err := os.Stat(m.thumbPath(item))
	return err == nil
}

func streamURL(id string, rendition bool) string {
	u := "/api/media/" + id + "/stream"
	if rendition {
		u += "?rendition=remux"
	}
	return u
}

func isRemuxContainer(ext string) bool {
	switch strings.ToLower(ext) {
	case "mkv", "ts", "m2ts":
		return true
	default:
		return false
	}
}

func unsupportedReason(reason string) bool {
	switch reason {
	case "codec_unsupported", "container_unsupported", "probe_failed",
		"no_ffmpeg", "remux_disabled":
		return true
	default:
		return false
	}
}

const remuxArgsFingerprint = "-hide_banner -nostdin -loglevel error -y -protocol_whitelist file -map 0:v:0 -map 0:a:0? -c copy -movflags +faststart -progress pipe:1 -nostats -f mp4"

func remuxArgs(input, output string) []string {
	return []string{
		"-hide_banner",
		"-nostdin",
		"-loglevel", "error",
		"-y",
		"-protocol_whitelist", "file",
		"-i", input,
		"-map", "0:v:0",
		"-map", "0:a:0?",
		"-c", "copy",
		"-movflags", "+faststart",
		"-progress", "pipe:1",
		"-nostats",
		"-f", "mp4",
		output,
	}
}

// tailBuffer keeps the last max bytes written to it.
type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-b.max:]...)
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.TrimSpace(string(b.buf))
}

func (b *tailBuffer) Len() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.buf)
}

// PruneCaches removes thumbnails and remux files whose indexed source is gone
// or whose cache key no longer matches the source. It runs after every scan;
// files being read and jobs in flight are never removed.
func (m *Manager) PruneCaches(items []library.Item) {
	tools := m.tools.Status()
	validThumbs := make(map[string]bool, len(items))
	validRemux := make(map[string]bool, len(items))
	for i := range items {
		it := &items[i]
		validThumbs[filepath.Clean(m.thumbPath(it))] = true
		if isRemuxContainer(it.Ext) && tools.FFmpeg {
			validRemux[filepath.Clean(m.remuxDest(m.remuxKey(it)))] = true
		}
	}
	active := make(map[string]bool)
	m.jobsMu.Lock()
	for _, job := range m.jobs {
		if job.status == StatusPreparing {
			active[job.key] = true
		}
	}
	m.jobsMu.Unlock()

	removed := 0
	if entries, err := os.ReadDir(m.thumbDir); err == nil {
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".jpg") {
				continue
			}
			path := filepath.Join(m.thumbDir, entry.Name())
			if validThumbs[filepath.Clean(path)] || m.cache.inUseCount(path) > 0 {
				continue
			}
			if os.Remove(path) == nil {
				removed++
			}
		}
	}
	if tools.FFmpeg {
		if entries, err := os.ReadDir(m.remuxDir); err == nil {
			for _, entry := range entries {
				name := entry.Name()
				lower := strings.ToLower(name)
				if entry.IsDir() || strings.HasSuffix(lower, ".part") {
					continue
				}
				path := filepath.Join(m.remuxDir, name)
				key := strings.TrimSuffix(name, filepath.Ext(name))
				switch {
				case strings.HasSuffix(lower, ".mp4"):
					if validRemux[filepath.Clean(path)] || active[key] || m.cache.inUseCount(path) > 0 {
						continue
					}
					if os.Remove(path) == nil {
						removed++
						_ = os.Remove(metaPathFor(path))
					}
				case strings.HasSuffix(lower, ".json"):
					mp4 := strings.TrimSuffix(path, ".json") + ".mp4"
					if validRemux[filepath.Clean(mp4)] || active[key] || m.cache.inUseCount(mp4) > 0 {
						continue
					}
					if os.Remove(path) == nil {
						removed++
					}
				}
			}
		}
	}
	if removed > 0 {
		m.logger.Info("stale cache pruned", "files", removed)
	}
}
