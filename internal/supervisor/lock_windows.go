//go:build windows

package supervisor

import (
	"errors"
	"os"
	"syscall"
)

var procLockFile = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFile")

func tryLockFile(f *os.File) (bool, error) {
	const (
		lockOffsetHigh     = 1 // Lock past EOF (4 GiB) so buffered reads can still show the PID.
		errorLockViolation = syscall.Errno(33)
	)
	ok, _, err := procLockFile.Call(f.Fd(), 0, lockOffsetHigh, 1, 0)
	if ok != 0 {
		return true, nil
	}
	if errors.Is(err, errorLockViolation) {
		return false, nil
	}
	return false, err
}
