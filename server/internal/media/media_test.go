package media

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"pocketmedia/internal/library"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRemuxKeyChanges(t *testing.T) {
	now := time.Unix(1760000000, 0)
	base := RemuxKey("id", 100, now, "7.1")
	if base != RemuxKey("id", 100, now, "7.1") {
		t.Fatal("key is not deterministic")
	}
	cases := []string{
		RemuxKey("id2", 100, now, "7.1"),
		RemuxKey("id", 101, now, "7.1"),
		RemuxKey("id", 100, now.Add(time.Second), "7.1"),
		RemuxKey("id", 100, now, "7.2"),
	}
	for i, other := range cases {
		if other == base {
			t.Fatalf("case %d did not change the key", i)
		}
	}
	if len(base) != 64 {
		t.Fatalf("key length = %d", len(base))
	}
}

func TestCacheEvictsOldestAndSkipsInUse(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<20, discardLogger())
	old := filepath.Join(dir, "thumbs", "old.jpg")
	mid := filepath.Join(dir, "thumbs", "mid.jpg")
	inUse := filepath.Join(dir, "remux", "busy.mp4")
	for _, p := range []string{old, mid, inUse} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, make([]byte, 400*1024), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-time.Hour)
	_ = os.Chtimes(old, past.Add(-time.Hour), past.Add(-time.Hour))
	_ = os.Chtimes(mid, past, past)
	_ = os.Chtimes(inUse, past.Add(time.Hour), past.Add(time.Hour))

	release := cache.Acquire(inUse)
	defer release()
	// Need 200 KiB more: only 1 MiB total, 1.2 MiB present.
	_, err := cache.Usage()
	if err != nil {
		t.Fatal(err)
	}
	if err := cache.EvictFor(0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("oldest file should be evicted: %v", err)
	}
	if _, err := os.Stat(mid); err != nil {
		t.Fatalf("mid file should be kept: %v", err)
	}
	if _, err := os.Stat(inUse); err != nil {
		t.Fatalf("in-use file should be kept: %v", err)
	}
}

func TestCacheTooSmall(t *testing.T) {
	cache := NewCache(t.TempDir(), 1000, discardLogger())
	if err := cache.EvictFor(2000); err != ErrCacheFull {
		t.Fatalf("err = %v", err)
	}
}

func TestMetaRoundTripAndTouch(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(dir, 1<<30, discardLogger())
	mp4 := filepath.Join(dir, "remux", "key.mp4")
	if err := os.MkdirAll(filepath.Dir(mp4), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mp4, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	created := time.Now().Add(-time.Hour)
	if err := writeRemuxMeta(metaPathFor(mp4), remuxMeta{Status: "ready", Size: 4, CreatedAt: created, LastUsedAt: created}); err != nil {
		t.Fatal(err)
	}
	cache.Touch(mp4)
	m, ok := readRemuxMeta(metaPathFor(mp4))
	if !ok || m.LastUsedAt.Before(created) {
		t.Fatalf("meta = %+v", m)
	}
}

func TestCleanupPartFiles(t *testing.T) {
	dir := t.TempDir()
	part := filepath.Join(dir, "remux", "x.mp4.part")
	if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(part, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	NewCache(dir, 1<<30, discardLogger()).CleanupPartFiles()
	if _, err := os.Stat(part); !os.IsNotExist(err) {
		t.Fatalf("part not removed: %v", err)
	}
}

func TestPruneCaches(t *testing.T) {
	work := t.TempDir()
	tools := NewTools(work, filepath.Join(work, "tmp"))
	tools.SetStatus(ToolsStatus{
		FFmpeg: true, FFprobe: true,
		FFmpegPath: "ffmpeg.exe", FFprobePath: "ffprobe.exe",
		FFmpegVersion: "v1", FFprobeVersion: "v1",
	})
	m, err := NewManager(filepath.Join(work, "cache"), filepath.Join(work, "tmp"), tools, Config{
		Remux: true, Thumbnails: true, CacheMaxGB: 5,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	item := library.Item{ID: "keep", Name: "keep.mkv", Size: 10, MTime: time.Unix(1000, 0), Ext: "mkv"}
	keepThumb := m.thumbPath(&item)
	if err := os.MkdirAll(filepath.Dir(keepThumb), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keepThumb, []byte("thumb"), 0o644); err != nil {
		t.Fatal(err)
	}
	staleThumb := filepath.Join(m.thumbDir, "stale-1-2.jpg")
	if err := os.WriteFile(staleThumb, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	keepRemux := m.remuxDest(m.remuxKey(&item))
	if err := os.WriteFile(keepRemux, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeRemuxMeta(metaPathFor(keepRemux), remuxMeta{Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	staleRemux := filepath.Join(m.remuxDir, "stale.mp4")
	if err := os.WriteFile(staleRemux, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeRemuxMeta(filepath.Join(m.remuxDir, "stale.json"), remuxMeta{Status: "ready"}); err != nil {
		t.Fatal(err)
	}

	m.PruneCaches([]library.Item{item})

	for _, keep := range []string{keepThumb, keepRemux, metaPathFor(keepRemux)} {
		if _, err := os.Stat(keep); err != nil {
			t.Fatalf("valid cache removed: %s", keep)
		}
	}
	for _, gone := range []string{staleThumb, staleRemux, filepath.Join(m.remuxDir, "stale.json")} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Fatalf("stale cache kept: %s", gone)
		}
	}
}
