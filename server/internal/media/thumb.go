package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"pocketmedia/internal/library"
)

// ErrThumbUnavailable means thumbnails are disabled or the tool is missing.
var ErrThumbUnavailable = errors.New("thumbnails unavailable")

type thumbCall struct {
	done chan struct{}
	path string
	err  error
}

func (m *Manager) thumbPath(item *library.Item) string {
	name := fmt.Sprintf("%s-%d-%d.jpg", item.ID, item.MTime.Unix(), item.Size)
	return filepath.Join(m.thumbDir, name)
}

// EnsureThumb returns a cached thumbnail, generating it once for concurrent
// callers. Generation is bounded to 10 seconds.
func (m *Manager) EnsureThumb(ctx context.Context, item *library.Item, sourcePath string) (string, error) {
	if !m.ThumbnailsAvailable() {
		return "", ErrThumbUnavailable
	}
	path := m.thumbPath(item)
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return path, nil
	}

	m.thumbMu.Lock()
	if call, ok := m.thumbCalls[path]; ok {
		m.thumbMu.Unlock()
		select {
		case <-call.done:
			return call.path, call.err
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	key := path
	call := &thumbCall{done: make(chan struct{})}
	m.thumbCalls[key] = call
	m.thumbMu.Unlock()

	generated, err := m.generateThumb(item, sourcePath, path)
	m.thumbMu.Lock()
	call.path = generated
	call.err = err
	close(call.done)
	delete(m.thumbCalls, key)
	m.thumbMu.Unlock()
	return generated, err
}

func (m *Manager) generateThumb(item *library.Item, sourcePath, path string) (string, error) {
	tools := m.tools.Status()
	if !tools.FFmpeg {
		return "", ErrThumbUnavailable
	}
	select {
	case m.thumbSem <- struct{}{}:
		defer func() { <-m.thumbSem }()
	case <-m.rootCtx.Done():
		return "", ErrThumbUnavailable
	}
	if info, err := os.Stat(path); err == nil && info.Size() > 0 {
		return path, nil
	}

	part := path + ".part"
	_ = os.Remove(part)
	ctx, cancel := context.WithTimeout(m.rootCtx, 10*time.Second)
	defer cancel()
	var lastErr error
	for _, seek := range []string{"1", "0"} {
		_ = os.Remove(part)
		cmd := exec.CommandContext(ctx, tools.FFmpegPath,
			"-hide_banner",
			"-nostdin",
			"-loglevel", "error",
			"-y",
			"-ss", seek,
			"-i", sourcePath,
			"-frames:v", "1",
			"-vf", "scale=480:-2",
			"-q:v", "3",
			"-f", "mjpeg",
			part,
		)
		hideWindow(cmd)
		cmd.Env = childEnv(m.tmpDir)
		if err := cmd.Run(); err != nil {
			lastErr = err
			if ctx.Err() != nil {
				break
			}
			continue
		}
		if info, err := os.Stat(part); err != nil || info.Size() == 0 {
			lastErr = fmt.Errorf("empty thumbnail")
			continue
		}
		if err := os.Rename(part, path); err != nil {
			lastErr = err
			continue
		}
		return path, nil
	}
	_ = os.Remove(part)
	if lastErr == nil {
		lastErr = ErrThumbUnavailable
	}
	m.logger.Debug("thumbnail generation failed", "media", item.ID, "error", lastErr)
	return "", lastErr
}
