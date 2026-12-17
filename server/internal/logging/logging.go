// Package logging writes slog records to rotating daily files and keeps the
// most recent lines in memory for the desktop log view.
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	filePrefix = "pocketmedia-"
	ringSize   = 500
)

// Options configures a Logger.
type Options struct {
	Dir        string
	Level      string
	MaxSizeMB  int
	MaxBackups int
}

// Logger owns the rolling file, the level var and the recent-lines ring.
type Logger struct {
	dir       string
	level     *slog.LevelVar
	logger    *slog.Logger
	writer    *rollingWriter
	ring      *ringBuffer
	closeOnce sync.Once
}

// Open creates dir if needed and opens today's log file.
func Open(opts Options) (*Logger, error) {
	if opts.MaxSizeMB <= 0 {
		opts.MaxSizeMB = 10
	}
	if opts.MaxBackups <= 0 {
		opts.MaxBackups = 7
	}
	w, err := newRollingWriter(opts.Dir, int64(opts.MaxSizeMB)*1024*1024, opts.MaxBackups)
	if err != nil {
		return nil, err
	}
	level := &slog.LevelVar{}
	level.Set(ParseLevel(opts.Level))
	ring := &ringBuffer{max: ringSize}
	handler := slog.NewTextHandler(io.MultiWriter(w, ring), &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: redact,
	})
	return &Logger{
		dir:    opts.Dir,
		level:  level,
		logger: slog.New(handler),
		writer: w,
		ring:   ring,
	}, nil
}

// Logger returns the slog logger.
func (l *Logger) Logger() *slog.Logger { return l.logger }

// Dir returns the log directory.
func (l *Logger) Dir() string { return l.dir }

// Path returns the file records are being written to.
func (l *Logger) Path() string { return l.writer.CurrentPath() }

// SetLevel changes the level of future records.
func (l *Logger) SetLevel(name string) { l.level.Set(ParseLevel(name)) }

// ParseLevel maps the configuration names to slog levels.
func ParseLevel(name string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Recent returns up to n recent log lines, oldest first.
func (l *Logger) Recent(n int) []string { return l.ring.Recent(n) }

// Close flushes and closes the log file.
func (l *Logger) Close() error {
	var err error
	l.closeOnce.Do(func() {
		err = l.writer.Close()
	})
	return err
}

func redact(_ []string, a slog.Attr) slog.Attr {
	key := strings.ToLower(a.Key)
	if strings.Contains(key, "token") ||
		strings.Contains(key, "session") ||
		strings.Contains(key, "cookie") ||
		strings.Contains(key, "authorization") ||
		strings.Contains(key, "secret") {
		return slog.String(a.Key, "[redacted]")
	}
	return a
}

// ringBuffer keeps the last max lines written to it.
type ringBuffer struct {
	mu    sync.Mutex
	lines []string
	next  int
	full  bool
	max   int
}

func (r *ringBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	line := strings.TrimRight(string(p), "\r\n")
	if line == "" {
		return len(p), nil
	}
	if len(r.lines) < r.max {
		r.lines = append(r.lines, line)
	} else {
		r.lines[r.next] = line
		r.next = (r.next + 1) % r.max
		r.full = true
	}
	return len(p), nil
}

func (r *ringBuffer) Recent(n int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n <= 0 || len(r.lines) == 0 {
		return nil
	}
	if n > len(r.lines) {
		n = len(r.lines)
	}
	out := make([]string, 0, n)
	if !r.full {
		start := len(r.lines) - n
		out = append(out, r.lines[start:]...)
		return out
	}
	start := r.next - n
	if start < 0 {
		start += len(r.lines)
	}
	for i := 0; i < n; i++ {
		out = append(out, r.lines[(start+i)%len(r.lines)])
	}
	return out
}

// rollingWriter appends to a file per day and rotates by size. It keeps at
// most maxBackups files, deleting the oldest by modification time.
type rollingWriter struct {
	mu         sync.Mutex
	dir        string
	maxSize    int64
	maxBackups int
	file       *os.File
	path       string
	day        string
	size       int64
	closed     bool
}

func newRollingWriter(dir string, maxSize int64, maxBackups int) (*rollingWriter, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create log directory: %w", err)
	}
	w := &rollingWriter{dir: dir, maxSize: maxSize, maxBackups: maxBackups}
	if err := w.openDay(time.Now()); err != nil {
		return nil, err
	}
	w.prune()
	return w, nil
}

func (w *rollingWriter) openDay(now time.Time) error {
	day := now.Format("20060102")
	path := filepath.Join(w.dir, filePrefix+day+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("stat log file: %w", err)
	}
	w.file = f
	w.path = path
	w.day = day
	w.size = info.Size()
	return nil
}

func (w *rollingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	now := time.Now()
	if now.Format("20060102") != w.day {
		if err := w.rotateDay(now); err != nil {
			return 0, err
		}
	}
	if w.maxSize > 0 && w.size > 0 && w.size+int64(len(p)) > w.maxSize {
		if err := w.rotateSize(now); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rollingWriter) rotateDay(now time.Time) error {
	if err := w.file.Close(); err != nil {
		return fmt.Errorf("close log file: %w", err)
	}
	if err := w.openDay(now); err != nil {
		return err
	}
	w.prune()
	return nil
}

func (w *rollingWriter) rotateSize(now time.Time) error {
	if err := w.file.Close(); err != nil {
		return fmt.Errorf("close log file: %w", err)
	}
	base := filePrefix + now.Format("20060102")
	for i := 1; i < 1000; i++ {
		path := filepath.Join(w.dir, fmt.Sprintf("%s-%d.log", base, i))
		if _, err := os.Stat(path); err == nil {
			continue
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return fmt.Errorf("open rotated log: %w", err)
		}
		w.file = f
		w.path = path
		w.day = now.Format("20060102")
		w.size = 0
		w.prune()
		return nil
	}
	return fmt.Errorf("too many rotated log files in %s", w.dir)
}

func (w *rollingWriter) prune() {
	entries, err := os.ReadDir(w.dir)
	if err != nil {
		return
	}
	type logFile struct {
		path    string
		modTime time.Time
	}
	var files []logFile
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, filePrefix) || !strings.HasSuffix(name, ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, logFile{path: filepath.Join(w.dir, name), modTime: info.ModTime()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modTime.After(files[j].modTime) })
	for i := w.maxBackups; i < len(files); i++ {
		if files[i].path == w.path {
			continue
		}
		_ = os.Remove(files[i].path)
	}
}

func (w *rollingWriter) CurrentPath() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.path
}

func (w *rollingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	if w.file == nil {
		return nil
	}
	if err := w.file.Sync(); err != nil {
		_ = w.file.Close()
		return err
	}
	return w.file.Close()
}

// Debug logs at debug level.
func (l *Logger) Debug(msg string, args ...any) { l.logger.Debug(msg, args...) }

// Info logs at info level.
func (l *Logger) Info(msg string, args ...any) { l.logger.Info(msg, args...) }

// Warn logs at warn level.
func (l *Logger) Warn(msg string, args ...any) { l.logger.Warn(msg, args...) }

// Error logs at error level.
func (l *Logger) Error(msg string, args ...any) { l.logger.Error(msg, args...) }
