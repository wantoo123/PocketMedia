//go:build windows

package applock

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

// Lock holds an exclusive handle to data/app.lock. Windows releases it when
// the process exits, so a crash never leaves a stale lock.
type Lock struct {
	handle windows.Handle
	path   string
}

// Acquire takes the exclusive lock at path.
func Acquire(path string) (*Lock, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, fmt.Errorf("lock path: %w", err)
	}
	h, err := windows.CreateFile(
		p,
		windows.GENERIC_READ|windows.GENERIC_WRITE,
		0, // no sharing: another process opens it only after this one exits
		nil,
		windows.OPEN_ALWAYS,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, ErrLocked
		}
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	return &Lock{handle: h, path: path}, nil
}

// Release closes the handle.
func (l *Lock) Release() error {
	if l == nil || l.handle == 0 {
		return nil
	}
	err := windows.CloseHandle(l.handle)
	l.handle = 0
	return err
}

// Path returns the lock file path.
func (l *Lock) Path() string { return l.path }
