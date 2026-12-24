package supervisor

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// acquireLockFile holds an OS lock until the file closes or the process exits.
// The recorded PID is for diagnostics. Keep the file in place so all
// contenders open the same file, even while ownership changes.
func acquireLockFile(stateDir string) (func(), error) {
	p := filepath.Join(stateDir, "supervisor.lock")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	locked, err := tryLockFile(f)
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", p, err)
	}
	if !locked {
		_ = f.Close()
		return nil, alreadyRunningErr(p)
	}
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return nil, err
	}
	if _, err := f.WriteString(strconv.Itoa(os.Getpid())); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() { _ = f.Close() }, nil
}

func readLockPID(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func alreadyRunningErr(p string) error {
	if pid := readLockPID(p); pid != "" {
		return fmt.Errorf("another supervisor is already running (pid %s, lock %s)", pid, p)
	}
	return fmt.Errorf("another supervisor is already running (lock %s)", p)
}
