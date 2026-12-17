package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// ToolsStatus is the detected state of the bundled ffmpeg and ffprobe.
type ToolsStatus struct {
	FFmpeg         bool   `json:"ffmpeg"`
	FFprobe        bool   `json:"ffprobe"`
	FFmpegVersion  string `json:"ffmpegVersion,omitempty"`
	FFprobeVersion string `json:"ffprobeVersion,omitempty"`
	FFmpegPath     string `json:"-"`
	FFprobePath    string `json:"-"`
}

// Tools detects and remembers the two bundled executables.
type Tools struct {
	baseDir string
	tmpDir  string
	mu      sync.RWMutex
	status  ToolsStatus
}

// NewTools returns a Tools for base/tools, using tmpDir for child TMP/TEMP.
func NewTools(baseDir, tmpDir string) *Tools {
	t := &Tools{baseDir: baseDir, tmpDir: tmpDir}
	t.Detect()
	return t
}

// Detect runs -version with a timeout and stores the result.
func (t *Tools) Detect() ToolsStatus {
	status := ToolsStatus{}
	ffmpeg := filepath.Join(t.baseDir, "tools", "ffmpeg.exe")
	ffprobe := filepath.Join(t.baseDir, "tools", "ffprobe.exe")
	if runtime.GOOS != "windows" {
		ffmpeg = filepath.Join(t.baseDir, "tools", "ffmpeg")
		ffprobe = filepath.Join(t.baseDir, "tools", "ffprobe")
	}
	status.FFmpegPath = ffmpeg
	status.FFprobePath = ffprobe
	if version, ok := t.probeVersion(ffmpeg); ok {
		status.FFmpeg = true
		status.FFmpegVersion = version
	}
	if version, ok := t.probeVersion(ffprobe); ok {
		status.FFprobe = true
		status.FFprobeVersion = version
	}
	t.mu.Lock()
	t.status = status
	t.mu.Unlock()
	return status
}

// SetStatus replaces the detected status, for example after a manual
// "detect again" from the desktop.
func (t *Tools) SetStatus(status ToolsStatus) {
	t.mu.Lock()
	t.status = status
	t.mu.Unlock()
}

// Status returns a copy of the current status.
func (t *Tools) Status() ToolsStatus {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.status
}

func (t *Tools) probeVersion(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "-version")
	hideWindow(cmd)
	cmd.Env = childEnv(t.tmpDir)
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	line := strings.TrimSpace(string(out))
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if i := strings.Index(line, " Copyright"); i > 0 {
		line = strings.TrimSpace(line[:i])
	}
	if line == "" {
		line = "(unknown version)"
	}
	// ffmpeg prints "ffmpeg version N-…", ffprobe "ffprobe version N-…".
	for _, prefix := range []string{"ffmpeg version ", "ffprobe version "} {
		line = strings.TrimPrefix(line, prefix)
	}
	return line, true
}

func childEnv(tmpDir string) []string {
	env := os.Environ()
	if tmpDir == "" {
		return env
	}
	filtered := env[:0]
	for _, kv := range env {
		upper := strings.ToUpper(kv)
		if strings.HasPrefix(upper, "TMP=") || strings.HasPrefix(upper, "TEMP=") {
			continue
		}
		filtered = append(filtered, kv)
	}
	filtered = append(filtered, "TMP="+tmpDir, "TEMP="+tmpDir)
	return filtered
}
