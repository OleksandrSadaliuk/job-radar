package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const startGrace = 30 * time.Second

type Lock struct {
	path string
	pid  int
}

type Existing struct {
	PID int    `json:"pid"`
	URL string `json:"url"`
}

var pingClient = &http.Client{
	Timeout:       2 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func Acquire(dir string) (*Lock, *Existing, error) {
	l := &Lock{path: filepath.Join(dir, "jobradar.lock"), pid: os.Getpid()}
	for range 2 {
		err := l.create()
		if err == nil {
			return l, nil, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, nil, err
		}
		if ex, live := running(l.path); live {
			return nil, ex, nil
		}
		if err := os.Remove(l.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
	}
	return nil, nil, fmt.Errorf("lock: could not take %s", l.path)
}

func (l *Lock) create() error {
	f, err := os.OpenFile(l.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(Existing{PID: l.pid})
	return errors.Join(err, f.Close())
}

func (l *Lock) Publish(url string) error {
	b, err := json.Marshal(Existing{PID: l.pid, URL: url})
	if err != nil {
		return err
	}
	return os.WriteFile(l.path, b, 0o600)
}

func (l *Lock) Release() error {
	b, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var ex Existing
	if json.Unmarshal(b, &ex) != nil || ex.PID != l.pid {
		return nil
	}
	return os.Remove(l.path)
}

func running(path string) (*Existing, bool) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	var ex Existing
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &ex)
	}
	if ex.URL == "" {
		return &ex, time.Since(info.ModTime()) < startGrace
	}
	return &ex, alive(ex.URL)
}

func alive(url string) bool {
	resp, err := pingClient.Get(url)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode < http.StatusBadRequest
}
