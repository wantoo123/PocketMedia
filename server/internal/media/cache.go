package media

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrCacheFull means the cache limit cannot accommodate the requested file
// even after evicting everything that is not in use.
var ErrCacheFull = errors.New("cache is full")

const remuxMetaExt = ".json"

type remuxMeta struct {
	Status     string    `json:"status"`
	Size       int64     `json:"size"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt"`
}

// Cache tracks files under data/cache and enforces the LRU limit.
type Cache struct {
	root   string
	limit  atomic.Int64
	logger *slog.Logger

	mu      sync.Mutex // serializes eviction
	inUseMu sync.Mutex
	inUse   map[string]int
}

// NewCache returns a cache rooted at root (data/cache).
func NewCache(root string, limitBytes int64, logger *slog.Logger) *Cache {
	c := &Cache{root: root, inUse: map[string]int{}, logger: logger}
	c.limit.Store(limitBytes)
	return c
}

// Root is the cache directory.
func (c *Cache) Root() string { return c.root }

// Limit returns the current limit in bytes.
func (c *Cache) Limit() int64 { return c.limit.Load() }

// SetLimit changes the limit; the next eviction enforces it.
func (c *Cache) SetLimit(limitBytes int64) { c.limit.Store(limitBytes) }

// Acquire marks path as being read. Call the returned function when done.
func (c *Cache) Acquire(path string) func() {
	key := filepath.Clean(path)
	c.inUseMu.Lock()
	c.inUse[key]++
	c.inUseMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.inUseMu.Lock()
			if c.inUse[key] <= 1 {
				delete(c.inUse, key)
			} else {
				c.inUse[key]--
			}
			c.inUseMu.Unlock()
		})
	}
}

func (c *Cache) inUseCount(path string) int {
	c.inUseMu.Lock()
	defer c.inUseMu.Unlock()
	return c.inUse[filepath.Clean(path)]
}

// Usage sums the bytes under the cache root.
func (c *Cache) Usage() (used int64, err error) {
	err = filepath.WalkDir(c.root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		used += info.Size()
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	return used, err
}

type cacheFile struct {
	path     string
	size     int64
	lastUsed time.Time
}

// EvictFor deletes least-recently-used files until used+need fits the limit.
func (c *Cache) EvictFor(need int64) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	limit := c.limit.Load()
	if need > limit {
		return ErrCacheFull
	}
	files, used, err := c.collect()
	if err != nil {
		return err
	}
	if used+need <= limit {
		return nil
	}
	sort.Slice(files, func(i, j int) bool { return files[i].lastUsed.Before(files[j].lastUsed) })
	for _, f := range files {
		if used+need <= limit {
			return nil
		}
		if c.inUseCount(f.path) > 0 {
			continue
		}
		if err := os.Remove(f.path); err != nil {
			if !errors.Is(err, fs.ErrNotExist) && c.logger != nil {
				c.logger.Warn("cache eviction failed", "path", f.path, "error", err)
			}
			continue
		}
		used -= f.size
		if strings.EqualFold(filepath.Ext(f.path), ".mp4") {
			jsonPath := strings.TrimSuffix(f.path, filepath.Ext(f.path)) + remuxMetaExt
			if c.inUseCount(jsonPath) == 0 {
				_ = os.Remove(jsonPath)
			}
		}
		if c.logger != nil {
			c.logger.Debug("cache evicted", "path", f.path, "bytes", f.size)
		}
	}
	if used+need > limit {
		return ErrCacheFull
	}
	return nil
}

func (c *Cache) collect() ([]cacheFile, int64, error) {
	var files []cacheFile
	var used int64
	err := filepath.WalkDir(c.root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".part") {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		last := info.ModTime()
		if strings.EqualFold(filepath.Ext(p), ".mp4") {
			if meta, ok := readRemuxMeta(metaPathFor(p)); ok && !meta.LastUsedAt.IsZero() {
				last = meta.LastUsedAt
			}
		}
		files = append(files, cacheFile{path: p, size: info.Size(), lastUsed: last})
		used += info.Size()
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	return files, used, err
}

// Touch marks a cache file as used now. Remux files keep their mtime because
// it is part of their ETag; their .json metadata carries lastUsedAt instead.
func (c *Cache) Touch(path string) {
	now := time.Now()
	if strings.EqualFold(filepath.Ext(path), ".mp4") {
		meta, ok := readRemuxMeta(metaPathFor(path))
		if !ok {
			if info, err := os.Stat(path); err == nil {
				meta = remuxMeta{Status: "ready", Size: info.Size(), CreatedAt: info.ModTime()}
			}
		}
		meta.LastUsedAt = now
		if err := writeRemuxMeta(metaPathFor(path), meta); err != nil && c.logger != nil {
			c.logger.Debug("update remux cache metadata failed", "error", err)
		}
		return
	}
	_ = os.Chtimes(path, now, now)
}

// CleanupPartFiles removes interrupted ffmpeg outputs at startup.
func (c *Cache) CleanupPartFiles() {
	_ = filepath.WalkDir(c.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(d.Name()), ".part") {
			_ = os.Remove(p)
		}
		return nil
	})
}

func metaPathFor(mp4 string) string {
	return strings.TrimSuffix(mp4, filepath.Ext(mp4)) + remuxMetaExt
}

func readRemuxMeta(path string) (remuxMeta, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return remuxMeta{}, false
	}
	var m remuxMeta
	if err := json.Unmarshal(data, &m); err != nil {
		return remuxMeta{}, false
	}
	return m, true
}

func writeRemuxMeta(path string, m remuxMeta) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0o644)
}

func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Chmod(name, perm); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
