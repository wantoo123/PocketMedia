package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScan(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "电影", "星际穿越.mp4"), 100)
	mustWrite(t, filepath.Join(dir, "剧集", "第一季", "第10集.mkv"), 200)
	mustWrite(t, filepath.Join(dir, "剧集", "第一季", "第2集.mkv"), 300)
	mustWrite(t, filepath.Join(dir, "notes.txt"), 10)
	mustWrite(t, filepath.Join(dir, ".hidden", "secret.mp4"), 10)
	mustWrite(t, filepath.Join(dir, "$RECYCLE.BIN", "old.mp4"), 10)
	mustWrite(t, filepath.Join(dir, "System Volume Information", "x.mp4"), 10)
	mustWrite(t, filepath.Join(dir, "top.mov"), 50)

	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	idx, err := lib.Scan(context.Background(), ScanOptions{Extensions: []string{"mp4", "mkv", "mov"}})
	if err != nil {
		t.Fatal(err)
	}
	if idx.Count != 4 {
		t.Fatalf("count = %d, items = %+v", idx.Count, idx.Items)
	}
	if idx.TotalBytes != 650 {
		t.Fatalf("bytes = %d", idx.TotalBytes)
	}
	if idx.ScanID == 0 || idx.ScannedAt.IsZero() {
		t.Fatalf("scan metadata missing: %+v", idx)
	}
	// Natural order: 第2集 before 第10集.
	var names []string
	for _, it := range idx.Items {
		names = append(names, it.Name)
	}
	if names[0] != "top.mov" && names[0] != "第2集.mkv" {
		t.Logf("names: %v", names)
	}
	var season []string
	for _, it := range idx.Items {
		if it.Folder == "剧集/第一季" {
			season = append(season, it.Name)
		}
	}
	if len(season) != 2 || season[0] != "第2集.mkv" || season[1] != "第10集.mkv" {
		t.Fatalf("natural order = %v", season)
	}
	var folderCount int
	for _, f := range idx.Folders {
		if f.Path == "剧集/第一季" && f.Count == 2 {
			folderCount++
		}
	}
	if folderCount != 1 {
		t.Fatalf("folders = %+v", idx.Folders)
	}
	for _, it := range idx.Items {
		if wasThumb := it.Playable; wasThumb == "" {
			t.Fatalf("playable empty for %+v", it)
		}
		if got, ok := idx.Find(it.ID); !ok || got.ID != it.ID {
			t.Fatalf("Find(%s) failed", it.ID)
		}
		if it.ID == "" || len(it.ID) != 32 {
			t.Fatalf("bad ID %q", it.ID)
		}
	}
	if idx.RootName != filepath.Base(dir) {
		t.Fatalf("root name = %q", idx.RootName)
	}
}

func TestIDsStableAcrossScans(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.mp4"), 1)
	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	first, err := lib.Scan(context.Background(), ScanOptions{Extensions: []string{"mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := lib.Scan(context.Background(), ScanOptions{Extensions: []string{"mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	if first.Items[0].ID != second.Items[0].ID {
		t.Fatalf("ID changed: %s vs %s", first.Items[0].ID, second.Items[0].ID)
	}
	if second.ScanID <= first.ScanID {
		t.Fatalf("scan id did not advance")
	}
}

func TestOpenFileConfined(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.mp4"), 3)
	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	if _, err := lib.OpenFile("a.mp4"); err != nil {
		t.Fatal(err)
	}
	bad := []string{"../a.mp4", "..\\a.mp4", "/a.mp4", `C:\Windows\win.ini`, "a.mp4:stream", "./a.mp4", ""}
	for _, name := range bad {
		if _, err := lib.OpenFile(name); err == nil {
			t.Errorf("OpenFile(%q) succeeded", name)
		}
		if _, ok := lib.AbsPath(name); ok {
			t.Errorf("AbsPath(%q) succeeded", name)
		}
	}
	if abs, ok := lib.AbsPath("a.mp4"); !ok || !filepath.IsAbs(abs) {
		t.Fatalf("AbsPath: %q %v", abs, ok)
	}
}

func TestProgressAndCancel(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 150; i++ {
		mustWrite(t, filepath.Join(dir, "v", itoa(i)+".mp4"), 1)
	}
	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	cancel()
	_, err = lib.Scan(ctx, ScanOptions{Extensions: []string{"mp4"}, Progress: func(int) { calls++ }})
	if err == nil {
		t.Fatal("expected canceled scan")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func mustWrite(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(-time.Hour)
	_ = os.Chtimes(path, now, now)
}

func TestScanExcludesProgramDirs(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "videos", "a.mp4"), 10)
	mustWrite(t, filepath.Join(dir, "data", "cache", "remux", "cached.mp4"), 20)
	mustWrite(t, filepath.Join(dir, "logs", "old.mp4"), 30)
	lib, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer lib.Close()
	idx, err := lib.Scan(context.Background(), ScanOptions{
		Extensions:  []string{"mp4"},
		ExcludeDirs: []string{filepath.Join(dir, "data"), filepath.Join(dir, "logs")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if idx.Count != 1 || idx.Items[0].Name != "a.mp4" {
		t.Fatalf("items = %+v", idx.Items)
	}
}
