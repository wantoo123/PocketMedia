package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCreatesDefaults(t *testing.T) {
	dir := t.TempDir()
	cfg, res, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Created {
		t.Fatal("expected Created")
	}
	if cfg.Server.Port != 7788 || cfg.Media.CacheMaxGB != 10 || !cfg.Media.Remux {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["schema"].(float64) != 1 {
		t.Fatalf("schema = %v", decoded["schema"])
	}
}

func TestLoadRecoversCorruptConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, res, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Recovered || res.BackupPath == "" {
		t.Fatalf("expected recovery: %+v", res)
	}
	if _, err := os.Stat(res.BackupPath); err != nil {
		t.Fatalf("backup missing: %v", err)
	}
	if cfg.Server.Port != 7788 {
		t.Fatalf("expected defaults, got %+v", cfg)
	}
	// The file on disk is valid again.
	if _, _, err := Load(dir); err != nil {
		t.Fatal(err)
	}
}

func TestSaveKeepsBackup(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	if err := cfg.Save(dir); err != nil {
		t.Fatal(err)
	}
	cfg.Server.Port = 8123
	if err := cfg.Save(dir); err != nil {
		t.Fatal(err)
	}
	bak, err := os.ReadFile(filepath.Join(dir, "config.json.bak"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(bak), "7788") {
		t.Fatalf("backup does not hold the previous config: %s", bak)
	}
	loaded, _, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Server.Port != 8123 {
		t.Fatalf("port = %d", loaded.Server.Port)
	}
}

func TestNormalizeBounds(t *testing.T) {
	cfg := Default()
	cfg.Server.Port = 1
	cfg.Server.MaxConcurrentStreams = 0
	cfg.Media.CacheMaxGB = 999
	cfg.Access.SessionHours = 0
	cfg.Logging.Level = "verbose"
	cfg.Library.Extensions = []string{".MP4", "mkv", "mp4", "bad ext", ""}
	cfg.UI.Theme = "neon"
	cfg.Normalize()
	if cfg.Server.Port != 1024 {
		t.Fatalf("port = %d", cfg.Server.Port)
	}
	if cfg.Server.MaxConcurrentStreams != 6 {
		t.Fatalf("streams = %d", cfg.Server.MaxConcurrentStreams)
	}
	if cfg.Media.CacheMaxGB != 10 {
		t.Fatalf("cache = %d", cfg.Media.CacheMaxGB)
	}
	if cfg.Access.SessionHours != 24 {
		t.Fatalf("session = %d", cfg.Access.SessionHours)
	}
	if cfg.Logging.Level != "info" || cfg.UI.Theme != "system" {
		t.Fatalf("normalize strings: %+v %+v", cfg.Logging, cfg.UI)
	}
	if len(cfg.Library.Extensions) != 2 || cfg.Library.Extensions[0] != "mp4" || cfg.Library.Extensions[1] != "mkv" {
		t.Fatalf("extensions = %v", cfg.Library.Extensions)
	}
}

func TestFutureSchemaIsBackedUp(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Schema = 99
	if err := cfg.Save(dir); err != nil {
		t.Fatal(err)
	}
	_, res, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Recovered || res.BackupPath == "" {
		t.Fatalf("future schema not backed up: %+v", res)
	}
}
