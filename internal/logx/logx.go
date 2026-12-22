package logx

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	// DefaultMaxBytes and DefaultKeep match SPEC §10.2: 5 MB x 3 files.
	DefaultMaxBytes = 5 << 20
	DefaultKeep     = 3
)

// Logger appends timestamped event lines to a file (with size-based rotation)
// and optionally mirrors them to stdout.
type Logger struct {
	mu       sync.Mutex
	path     string
	file     *os.File
	written  int64
	stdout   bool
	maxBytes int64
	keep     int
}

func Open(path string, stdout bool) (*Logger, error) {
	return OpenWithLimit(path, stdout, DefaultMaxBytes, DefaultKeep)
}

func OpenWithLimit(path string, stdout bool, maxBytes int64, keep int) (*Logger, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	var size int64
	if st, err := f.Stat(); err == nil {
		size = st.Size()
	}
	return &Logger{path: path, file: f, written: size, stdout: stdout, maxBytes: maxBytes, keep: keep}, nil
}

func (l *Logger) Eventf(host, format string, args ...any) {
	line := fmt.Sprintf("%s [host=%s] %s\n",
		time.Now().Format("2006-01-02 15:04:05"), host, fmt.Sprintf(format, args...))
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		if l.maxBytes > 0 && l.written+int64(len(line)) > l.maxBytes {
			l.rotateLocked()
		}
		if l.file != nil {
			n, _ := l.file.WriteString(line)
			l.written += int64(n)
		}
	}
	if l.stdout {
		_, _ = os.Stdout.WriteString(line)
	}
}

// rotateLocked closes the current file, shifts .1...keep one slot up, and
// reopens an empty active file. Caller must hold l.mu.
func (l *Logger) rotateLocked() {
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	if l.keep > 0 {
		_ = os.Remove(fmt.Sprintf("%s.%d", l.path, l.keep))
		for i := l.keep - 1; i >= 1; i-- {
			_ = os.Rename(fmt.Sprintf("%s.%d", l.path, i), fmt.Sprintf("%s.%d", l.path, i+1))
		}
		_ = os.Rename(l.path, l.path+".1")
	} else {
		_ = os.Remove(l.path)
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	l.file = f
	l.written = 0
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		err := l.file.Close()
		l.file = nil
		return err
	}
	return nil
}
