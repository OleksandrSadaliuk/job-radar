package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readLines(t *testing.T, path string) []map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(raw), []byte("\n")) {
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatalf("not json: %q", line)
		}
		out = append(out, m)
	}
	return out
}

func TestNewLoggerWritesJSONLines(t *testing.T) {
	tests := []struct {
		name      string
		debug     bool
		wantLines int
	}{
		{"info level hides debug", false, 1},
		{"debug level shows debug", true, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "nested")
			log, closer := newLogger(dir, tt.debug)
			defer func() { _ = closer.Close() }()
			log.Debug("dbg", "k", 1)
			log.Info("hello", "k", "v")
			lines := readLines(t, filepath.Join(dir, "jobradar.log"))
			if len(lines) != tt.wantLines {
				t.Fatalf("lines = %d, want %d", len(lines), tt.wantLines)
			}
			last := lines[len(lines)-1]
			if last["msg"] != "hello" || last["k"] != "v" || last["level"] != "INFO" {
				t.Errorf("line = %v", last)
			}
		})
	}
}

func TestNewLoggerFallsBackWhenDirUnusable(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	log := NewLogger(filepath.Join(blocker, "sub"), false)
	if log == nil {
		t.Fatal("nil logger")
	}
	log.Info("goes to stderr")
}

func TestRotatingWriterKeepsThreeFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "jobradar.log")
	w, err := newRotatingWriter(path, 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	chunks := []string{"aaaaaaaa\n", "bbbbbbbb\n", "cccccccc\n", "dddddddd\n", "eeeeeeee\n"}
	for _, c := range chunks {
		if _, err := w.Write([]byte(c)); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		file string
		want string
	}{
		{"jobradar.log", "eeeeeeee\n"},
		{"jobradar.log.1", "dddddddd\n"},
		{"jobradar.log.2", "cccccccc\n"},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got, err := os.ReadFile(filepath.Join(dir, tt.file))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Errorf("content = %q, want %q", got, tt.want)
			}
		})
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("files = %s, want exactly 3", strings.Join(names, ","))
	}
}

func TestRotatingWriterDoesNotRotateEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	w, err := newRotatingWriter(path, 4, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if _, err := w.Write([]byte("much longer than the limit\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Errorf("rotated an empty file: %v", err)
	}
}

func TestRotatingWriterAppendsToExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := newRotatingWriter(path, 1000, 3)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("new\n"))
	_ = w.Close()
	got, _ := os.ReadFile(path)
	if string(got) != "old\nnew\n" {
		t.Errorf("content = %q", got)
	}
}

func TestRotatingWriterSurvivesFailedRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.log")
	if err := os.MkdirAll(filepath.Join(path+".1", "keep"), 0o755); err != nil {
		t.Fatal(err)
	}
	w, err := newRotatingWriter(path, 10, 3)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	if _, err := w.Write([]byte("first line\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("second line\n")); err != nil {
		t.Fatalf("write after failed rotation: %v", err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "second line") {
		t.Errorf("content = %q", got)
	}
}
