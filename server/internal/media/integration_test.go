package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"pocketmedia/internal/library"
)

// ffmpegDir finds the bundled LGPL build used by the repository. The test is
// skipped when it is absent (for example in a pure source checkout).
func ffmpegDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "third_party", "ffmpeg", "windows-amd64"))
	if err != nil {
		t.Skip("no ffmpeg directory")
	}
	if _, err := os.Stat(filepath.Join(dir, "ffmpeg.exe")); err != nil {
		t.Skip("bundled ffmpeg is absent")
	}
	return dir
}

func TestRemuxAndThumbIntegration(t *testing.T) {
	if _, err := exec.LookPath("cmd"); err != nil {
		t.Skip("Windows only")
	}
	ffDir := ffmpegDir(t)
	ffmpeg := filepath.Join(ffDir, "ffmpeg.exe")
	ffprobe := filepath.Join(ffDir, "ffprobe.exe")
	work := t.TempDir()
	source := filepath.Join(work, "源 视频🎬.mkv")
	gen := exec.Command(ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "2",
		"-c:v", "libopenh264", "-b:v", "300k", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k", "-shortest",
		source,
	)
	hideWindow(gen)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot encode a test video with this ffmpeg build: %v %s", err, out)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	item := &library.Item{
		ID:      "integration-test",
		Name:    filepath.Base(source),
		Size:    info.Size(),
		MTime:   info.ModTime(),
		Ext:     "mkv",
		RelPath: filepath.Base(source),
	}

	tools := NewTools(ffDir, work)
	tools.SetStatus(ToolsStatus{
		FFmpeg:         true,
		FFprobe:        true,
		FFmpegPath:     ffmpeg,
		FFprobePath:    ffprobe,
		FFmpegVersion:  "integration-test",
		FFprobeVersion: "integration-test",
	})
	cfg := Config{Remux: true, Thumbnails: true, CacheMaxGB: 5}
	m, err := NewManager(filepath.Join(work, "cache"), filepath.Join(work, "tmp"), tools, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()

	if status, reason := m.Prepare(item, source); status != StatusPreparing {
		t.Fatalf("prepare = %s %s", status, reason)
	}
	deadline := time.Now().Add(20 * time.Second)
	var playback Playback
	for time.Now().Before(deadline) {
		playback = m.Playback(item)
		if playback.Status == StatusReady || playback.Status == StatusFailed || playback.Mode == ModeUnsupported {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if playback.Mode != ModeRemux || playback.Status != StatusReady {
		t.Fatalf("playback = %+v", playback)
	}
	path, ok := m.RemuxPath(item)
	if !ok {
		t.Fatal("RemuxPath missing after ready")
	}
	if st, err := os.Stat(path); err != nil || st.Size() == 0 {
		t.Fatalf("remux output: %v", err)
	}
	probe, err := Probe(context.Background(), ffprobe, path, work)
	if err != nil {
		t.Fatal(err)
	}
	if probe.VideoCodec != "h264" || probe.AudioCodec != "aac" {
		t.Fatalf("remux codecs = %+v", probe)
	}

	thumb, err := m.EnsureThumb(context.Background(), item, source)
	if err != nil {
		t.Fatalf("thumbnail: %v", err)
	}
	if st, err := os.Stat(thumb); err != nil || st.Size() == 0 {
		t.Fatalf("thumbnail file: %v", err)
	}
	if !m.HasThumb(item) {
		t.Fatal("HasThumb is false after generation")
	}
}

func TestUnsupportedCodecIntegration(t *testing.T) {
	if _, err := exec.LookPath("cmd"); err != nil {
		t.Skip("Windows only")
	}
	ffDir := ffmpegDir(t)
	ffmpeg := filepath.Join(ffDir, "ffmpeg.exe")
	work := t.TempDir()
	source := filepath.Join(work, "unsupported.mkv")
	gen := exec.Command(ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=160x90:rate=10",
		"-t", "1", "-c:v", "mpeg4", "-q:v", "8",
		source,
	)
	hideWindow(gen)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Skipf("cannot encode a test video: %v %s", err, out)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	item := &library.Item{ID: "unsupported-test", Name: "unsupported.mkv", Size: info.Size(), MTime: info.ModTime(), Ext: "mkv"}
	tools := NewTools(ffDir, work)
	tools.SetStatus(ToolsStatus{
		FFmpeg: true, FFprobe: true,
		FFmpegPath: ffmpeg, FFprobePath: filepath.Join(ffDir, "ffprobe.exe"),
		FFmpegVersion: "integration-test", FFprobeVersion: "integration-test",
	})
	m, err := NewManager(filepath.Join(work, "cache"), filepath.Join(work, "tmp"), tools, Config{Remux: true, Thumbnails: true, CacheMaxGB: 5}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if status, _ := m.Prepare(item, source); status != StatusPreparing {
		t.Fatalf("prepare = %s", status)
	}
	deadline := time.Now().Add(15 * time.Second)
	var playback Playback
	for time.Now().Before(deadline) {
		playback = m.Playback(item)
		if playback.Mode == ModeUnsupported || playback.Status == StatusFailed {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if playback.Mode != ModeUnsupported || playback.Reason != "codec_unsupported" {
		t.Fatalf("playback = %+v", playback)
	}
	if _, ok := m.RemuxPath(item); ok {
		t.Fatal("unsupported codec produced a remux file")
	}
}
