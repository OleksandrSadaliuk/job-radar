package config

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
)

const (
	logFileName   = "jobradar.log"
	logMaxBytes   = 5 * 1024 * 1024
	logTotalFiles = 3
)

func NewLogger(dir string, debug bool) *slog.Logger {
	logger, _ := newLogger(dir, debug)
	return logger
}

func newLogger(dir string, debug bool) (*slog.Logger, io.Closer) {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
	}
	var out io.Writer = os.Stderr
	var closer io.Closer = nopCloser{}
	if err := os.MkdirAll(dir, dirPerm); err == nil {
		if w, err := newRotatingWriter(filepath.Join(dir, logFileName), logMaxBytes, logTotalFiles); err == nil {
			out = w
			closer = w
		}
	}
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: level})), closer
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

type rotatingWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	files    int
	file     *os.File
	size     int64
}

func newRotatingWriter(path string, maxBytes int64, files int) (*rotatingWriter, error) {
	w := &rotatingWriter{path: path, maxBytes: maxBytes, files: files}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *rotatingWriter) open() error {
	file, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open log: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return fmt.Errorf("stat log: %w", err)
	}
	w.file = file
	w.size = info.Size()
	return nil
}

func (w *rotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			if openErr := w.open(); openErr != nil {
				return 0, err
			}
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *rotatingWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		return fmt.Errorf("close log: %w", err)
	}
	backups := w.files - 1
	if backups < 1 {
		_ = os.Remove(w.path)
		return w.open()
	}
	_ = os.Remove(w.backupName(backups))
	for i := backups - 1; i >= 1; i-- {
		if err := os.Rename(w.backupName(i), w.backupName(i+1)); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("rotate log: %w", err)
		}
	}
	if err := os.Rename(w.path, w.backupName(1)); err != nil {
		return fmt.Errorf("rotate log: %w", err)
	}
	return w.open()
}

func (w *rotatingWriter) backupName(n int) string {
	return w.path + "." + strconv.Itoa(n)
}

func (w *rotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.file.Close()
}
