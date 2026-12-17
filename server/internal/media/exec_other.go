//go:build !windows

package media

import "os/exec"

// hideWindow is a no-op away from Windows.
func hideWindow(_ *exec.Cmd) {}
