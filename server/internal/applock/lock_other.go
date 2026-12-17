//go:build !windows

package applock

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Lock is a best-effort fallback for development builds on other systems.
type Lock struct {
	file *os.File
	path string
}

// Acquire creates path exclusively.
func Acquire(path string) (*Lock, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	_, _ = f.WriteString("pocketmedia\n")
	return &Lock{file: f, path: path}, nil
}

// Release removes the lock file.
func (l *Lock) Release() error {
	if l == nil || l.file == nil {
		return nil
	}
	err := l.file.Close()
	_ = os.Remove(l.path)
	l.file = nil
	return err
}

// Path returns the lock file path.
func (l *Lock) Path() string { return l.path }
