// Package config loads, validates and atomically saves PocketMedia's JSON
// configuration. It never writes outside the directory it is given.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Schema is the configuration schema written by this version.
const Schema = 1

// FileName is the configuration file name inside the data directory.
const FileName = "config.json"

// DefaultExtensions is the video extension whitelist of V1.
var DefaultExtensions = []string{
	"mp4", "m4v", "mov", "webm", "mkv", "avi", "wmv", "flv", "ts", "m2ts",
}

// Config is data/config.json.
type Config struct {
	Schema  int           `json:"schema"`
	Library LibraryConfig `json:"library"`
	Server  ServerConfig  `json:"server"`
	Media   MediaConfig   `json:"media"`
	Access  AccessConfig  `json:"access"`
	UI      UIConfig      `json:"ui"`
	Logging LoggingConfig `json:"logging"`
}

type LibraryConfig struct {
	Dir        string   `json:"dir"`
	Extensions []string `json:"extensions"`
}

type ServerConfig struct {
	Port                 int `json:"port"`
	PortFallback         int `json:"portFallback"`
	MaxConcurrentStreams int `json:"maxConcurrentStreams"`
}

type MediaConfig struct {
	Remux      bool `json:"remux"`
	Thumbnails bool `json:"thumbnails"`
	CacheMaxGB int  `json:"cacheMaxGB"`
}

type AccessConfig struct {
	SessionHours     int  `json:"sessionHours"`
	AllowOnlyPrivate bool `json:"allowOnlyPrivate"`
}

type UIConfig struct {
	Theme    string `json:"theme"`
	Language string `json:"language"`
}

type LoggingConfig struct {
	Level      string `json:"level"`
	MaxSizeMB  int    `json:"maxSizeMB"`
	MaxBackups int    `json:"maxBackups"`
}

// Default returns the V1 defaults.
func Default() *Config {
	return &Config{
		Schema: Schema,
		Library: LibraryConfig{
			Dir:        "videos",
			Extensions: append([]string(nil), DefaultExtensions...),
		},
		Server: ServerConfig{
			Port:                 7788,
			PortFallback:         10,
			MaxConcurrentStreams: 6,
		},
		Media: MediaConfig{
			Remux:      true,
			Thumbnails: true,
			CacheMaxGB: 10,
		},
		Access: AccessConfig{
			SessionHours:     24,
			AllowOnlyPrivate: true,
		},
		UI: UIConfig{
			Theme:    "system",
			Language: "zh-CN",
		},
		Logging: LoggingConfig{
			Level:      "info",
			MaxSizeMB:  10,
			MaxBackups: 7,
		},
	}
}

// LoadResult reports what Load found and repaired.
type LoadResult struct {
	Created    bool
	Recovered  bool
	BackupPath string
}

// Load reads dir/config.json. A missing file is created from defaults. A
// corrupt file is copied to config.json.corrupt-<timestamp> and replaced by
// defaults; the returned result says so.
func Load(dir string) (*Config, LoadResult, error) {
	var result LoadResult
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, result, fmt.Errorf("create data directory: %w", err)
	}
	path := filepath.Join(dir, FileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		c := Default()
		if saveErr := c.Save(dir); saveErr != nil {
			return c, LoadResult{Created: true}, saveErr
		}
		result.Created = true
		return c, result, nil
	}
	if err != nil {
		return nil, result, fmt.Errorf("read config: %w", err)
	}

	c := Default()
	if err := json.Unmarshal(data, c); err != nil {
		backup := filepath.Join(dir, "config.json.corrupt-"+time.Now().Format("20060102-150405"))
		if copyErr := os.WriteFile(backup, data, 0o644); copyErr != nil {
			return Default(), LoadResult{Recovered: true}, fmt.Errorf("config is corrupt (%v) and the backup failed: %w", err, copyErr)
		}
		c = Default()
		if saveErr := c.Save(dir); saveErr != nil {
			return c, LoadResult{Recovered: true, BackupPath: backup}, saveErr
		}
		return c, LoadResult{Recovered: true, BackupPath: backup}, nil
	}

	futureSchema := c.Schema > Schema
	if futureSchema {
		// Keep unknown fields from a newer version out of this build's
		// memory, but never destroy the file without a backup.
		backup := filepath.Join(dir, "config.json.corrupt-"+time.Now().Format("20060102-150405"))
		_ = os.WriteFile(backup, data, 0o644)
		c = Default()
		result.Recovered = true
		result.BackupPath = backup
	}
	c.Normalize()
	if futureSchema {
		if err := c.Save(dir); err != nil {
			return c, result, err
		}
	}
	return c, result, nil
}

// Save writes the configuration atomically to dir/config.json, keeping the
// previous file as config.json.bak.
func (c *Config) Save(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	c.Normalize()
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	path := filepath.Join(dir, FileName)

	if old, readErr := os.ReadFile(path); readErr == nil {
		_ = os.WriteFile(filepath.Join(dir, FileName+".bak"), old, 0o644)
	}

	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("close temp config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		// Windows can refuse a rename over a file an indexer holds open.
		// A retry after a short pause is enough in practice.
		time.Sleep(50 * time.Millisecond)
		if retryErr := os.Rename(tmpName, path); retryErr != nil {
			_ = os.Remove(tmpName)
			return fmt.Errorf("replace config: %w", err)
		}
	}
	return nil
}

// Clone returns a deep copy safe to hand to other goroutines.
func (c *Config) Clone() *Config {
	if c == nil {
		return Default()
	}
	clone := *c
	clone.Library.Extensions = append([]string(nil), c.Library.Extensions...)
	return &clone
}

// Normalize applies defaults and bounds to every field. It is safe to call
// more than once.
func (c *Config) Normalize() {
	if c.Schema <= 0 {
		c.Schema = Schema
	}
	c.Library.Dir = strings.TrimSpace(c.Library.Dir)
	if c.Library.Dir == "" {
		c.Library.Dir = "videos"
	}
	c.Library.Dir = filepath.Clean(c.Library.Dir)
	c.Library.Extensions = normalizeExtensions(c.Library.Extensions)

	c.Server.Port = clamp(c.Server.Port, 1024, 65535, 7788)
	c.Server.PortFallback = clamp(c.Server.PortFallback, 0, 100, 10)
	c.Server.MaxConcurrentStreams = clamp(c.Server.MaxConcurrentStreams, 1, 32, 6)

	if c.Media.CacheMaxGB < 5 || c.Media.CacheMaxGB > 50 {
		c.Media.CacheMaxGB = 10
	}

	c.Access.SessionHours = clamp(c.Access.SessionHours, 1, 720, 24)

	switch c.UI.Theme {
	case "system", "dark", "light":
	default:
		c.UI.Theme = "system"
	}
	c.UI.Language = "zh-CN"

	switch c.Logging.Level {
	case "debug", "info", "warn", "error":
	default:
		c.Logging.Level = "info"
	}
	c.Logging.MaxSizeMB = clamp(c.Logging.MaxSizeMB, 1, 100, 10)
	c.Logging.MaxBackups = clamp(c.Logging.MaxBackups, 1, 30, 7)
}

func normalizeExtensions(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, ext := range in {
		ext = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(ext, ".")))
		if ext == "" {
			continue
		}
		ok := true
		for _, r := range ext {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
				ok = false
				break
			}
		}
		if !ok || seen[ext] {
			continue
		}
		seen[ext] = true
		out = append(out, ext)
	}
	if len(out) == 0 {
		return append([]string(nil), DefaultExtensions...)
	}
	return out
}

func clamp(v, lo, hi, def int) int {
	if v < lo || v > hi {
		if v == 0 {
			return def
		}
		if v < lo {
			return lo
		}
		return hi
	}
	return v
}
