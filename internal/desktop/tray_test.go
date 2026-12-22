package desktop

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

type blockingRunner struct {
	fake.Runner
	release chan struct{}
}

func (b *blockingRunner) RunNow(ctx context.Context, trigger string) (domain.Run, error) {
	<-b.release
	return b.Runner.RunNow(ctx, trigger)
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type trayEnv struct {
	runner         *blockingRunner
	paused         bool
	pauses, resume int
	logs           syncBuffer
}

func newTray(t *testing.T) (menu, *trayEnv) {
	e := &trayEnv{runner: &blockingRunner{release: make(chan struct{})}}
	m := menu{ctx: context.Background(), d: TrayDeps{
		Runner:    e.runner,
		OpenURL:   func() {},
		Pause:     func() { e.paused = true; e.pauses++ },
		Resume:    func() { e.paused = false; e.resume++ },
		Paused:    func() bool { return e.paused },
		Quit:      func() {},
		Autostart: tempAutostart(t),
		Exe:       `C:\apps\jobradar.exe`,
		Log:       slog.New(slog.NewTextHandler(&e.logs, nil)),
	}}
	return m, e
}

func waitTriggers(t *testing.T, r *blockingRunner, want []string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !slices.Equal(r.Triggers(), want) {
		if time.Now().After(deadline) {
			t.Fatalf("triggers = %v, want %v", r.Triggers(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestTrayRunNowDoesNotBlock(t *testing.T) {
	m, e := newTray(t)
	m.runNow()
	close(e.runner.release)
	waitTriggers(t, e.runner, []string{"tray"})
}

func TestTrayRunNowLogsError(t *testing.T) {
	m, e := newTray(t)
	e.runner.Err = errors.New("busy")
	close(e.runner.release)
	m.runNow()
	waitTriggers(t, e.runner, []string{"tray"})
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(e.logs.String(), "busy") && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !strings.Contains(e.logs.String(), "busy") {
		t.Errorf("logs = %q", e.logs.String())
	}
}

func TestTrayTogglePause(t *testing.T) {
	m, e := newTray(t)
	if !m.togglePause() || pauseLabel(true) != "Resume schedule" {
		t.Fatal("first toggle should pause")
	}
	if m.togglePause() || pauseLabel(false) != "Pause schedule" {
		t.Fatal("second toggle should resume")
	}
	if e.pauses != 1 || e.resume != 1 {
		t.Errorf("pauses=%d resumes=%d", e.pauses, e.resume)
	}
}

func TestTrayToggleAutostart(t *testing.T) {
	m, _ := newTray(t)
	if !m.toggleAutostart() || !m.d.Autostart.Enabled() {
		t.Fatal("first toggle should enable")
	}
	if m.toggleAutostart() || m.d.Autostart.Enabled() {
		t.Fatal("second toggle should disable")
	}
}
