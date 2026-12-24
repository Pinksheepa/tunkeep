package supervisor

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tunkeep/internal/procutil"
)

func TestInstanceLockBlocksSecondAndReacquiresAfterRelease(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "supervisor.lock")
	release, err := acquireLockFile(dir)
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	t.Cleanup(func() {
		if release != nil {
			release()
		}
	})
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read lock file: %v", err)
	}
	if got, want := strings.TrimSpace(string(b)), strconv.Itoa(os.Getpid()); got != want {
		t.Fatalf("lock file = %q, want pid %q", got, want)
	}

	if secondRelease, err := acquireLockFile(dir); err == nil {
		secondRelease()
		t.Fatalf("second acquire succeeded while lock held")
	} else if !strings.Contains(err.Error(), "already running") {
		t.Fatalf("unexpected conflict error: %v", err)
	}

	release()
	release = nil
	release2, err := acquireLockFile(dir)
	if err != nil {
		t.Fatalf("re-acquire after release: %v", err)
	}
	release2()
}

// A lock file left behind by a crashed or pre-reboot supervisor whose pid was
// later reused must not block startup: exclusion comes from the OS lock, not
// from probing the pid.
func TestInstanceLockIgnoresStaleFileWithLivePID(t *testing.T) {
	pid := os.Getppid()
	if !procutil.Alive(pid) {
		t.Skip("test requires a live parent process")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "supervisor.lock")
	if err := os.WriteFile(p, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		t.Fatal(err)
	}
	release, err := acquireLockFile(dir)
	if err != nil {
		t.Fatalf("stale lock file rejected startup: %v", err)
	}
	defer release()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read lock file: %v", err)
	}
	if got, want := strings.TrimSpace(string(b)), strconv.Itoa(os.Getpid()); got != want {
		t.Fatalf("lock file = %q, want pid %q", got, want)
	}
}
