//go:build !windows

package procutil

import (
	"errors"
	"syscall"
)

// Alive reports whether a process with the given pid exists.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	if err == nil {
		return true
	}
	return errors.Is(err, syscall.EPERM)
}

// HideWindow is a no-op outside Windows.
func HideWindow() *syscall.SysProcAttr {
	return nil
}
