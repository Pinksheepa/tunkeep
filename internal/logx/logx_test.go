package logx

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRotateBySize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "host.log")

	l, err := OpenWithLimit(path, false, 120, 3)
	if err != nil {
		t.Fatalf("OpenWithLimit: %v", err)
	}
	defer l.Close()

	// Each line is ~50 bytes; 40 lines force multiple rotations.
	for i := 0; i < 40; i++ {
		l.Eventf("h", "line-%02d payload-abcdefghij", i)
	}
	l.Close()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("active log missing: %v", err)
	}
	for i := 1; i <= 3; i++ {
		if _, err := os.Stat(path + "." + itoa(i)); err != nil {
			t.Errorf("rotated file .%d missing: %v", i, err)
		}
	}
	if _, err := os.Stat(path + ".4"); !os.IsNotExist(err) {
		t.Errorf("rotated file .4 should not exist (keep=3)")
	}

	// The newest line must be in the active file.
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), "line-39 ") {
		t.Errorf("active log does not contain the latest line: %q", string(b))
	}
	// Active file must stay within one line of the limit.
	if len(b) > 120+80 {
		t.Errorf("active log unexpectedly large: %d bytes", len(b))
	}
}

func TestReopenAppendsToExistingSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "h.log")

	l, _ := OpenWithLimit(path, false, 1000, 3)
	l.Eventf("h", "aaaaaaaaaa")
	l.Close()

	// Reopen: written must be seeded from file size so rotation still triggers.
	l2, err := OpenWithLimit(path, false, 1000, 3)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	l2.Eventf("h", "bbbbbbbbbb")
	l2.Close()
	b, _ := os.ReadFile(path)
	s := string(b)
	if !strings.Contains(s, "aaaaaaaaaa") || !strings.Contains(s, "bbbbbbbbbb") {
		t.Fatalf("reopen dropped content: %q", s)
	}
}

func itoa(n int) string {
	return string(rune('0' + n))
}
