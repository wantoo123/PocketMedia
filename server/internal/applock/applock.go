// Package applock prevents two PocketMedia processes from running from the
// same portable directory at once.
package applock

import "errors"

// ErrLocked means another process holds the lock for this directory.
var ErrLocked = errors.New("PocketMedia is already running from this directory")
