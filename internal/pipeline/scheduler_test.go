package pipeline

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

func TestScheduler(t *testing.T) {
	clock := fake.NewClock(start)
	s := NewScheduler(clock, nil)
	waits := make(chan time.Duration)
	ticks := make(chan time.Time)
	s.after = func(d time.Duration) <-chan time.Time {
		waits <- d
		return ticks
	}
	s.jitter = func(d time.Duration) time.Duration { return d }
	var interval atomic.Int64
	interval.Store(int64(time.Hour))
	settings := func() domain.Settings { return domain.Settings{Interval: time.Duration(interval.Load())} }
	runner := &fake.Runner{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Start(ctx, runner, settings)

	if w := <-waits; w != time.Minute {
		t.Errorf("first wait = %v, want 1m", w)
	}
	if got := s.NextAt(); !got.Equal(start.Add(time.Minute)) {
		t.Errorf("NextAt = %v", got)
	}
	tick := func() time.Duration {
		ticks <- clock.Now()
		return <-waits
	}
	if w := tick(); w != 66*time.Minute {
		t.Errorf("wait = %v, want 66m", w)
	}
	if got := runner.Triggers(); len(got) != 1 || got[0] != "schedule" {
		t.Errorf("triggers = %v", got)
	}

	interval.Store(int64(2 * time.Hour))
	s.Pause()
	if w := tick(); w != 132*time.Minute {
		t.Errorf("wait after settings change = %v, want 132m", w)
	}
	if got := len(runner.Triggers()); got != 1 {
		t.Errorf("paused scheduler ran: %d triggers", got)
	}

	s.Resume()
	runner.Busy = true
	tick()
	if got := len(runner.Triggers()); got != 1 {
		t.Errorf("ran while busy: %d triggers", got)
	}
	runner.Busy = false
	interval.Store(0)
	if w := tick(); w != 6*time.Hour+36*time.Minute {
		t.Errorf("zero interval wait = %v, want default plus jitter", w)
	}
	if got := len(runner.Triggers()); got != 2 {
		t.Errorf("triggers after resume = %d, want 2", got)
	}
}

func TestDefaultJitterBound(t *testing.T) {
	s := NewScheduler(fake.NewClock(start), nil)
	for range 100 {
		if j := s.jitter(10); j < 0 || j >= 10 {
			t.Fatalf("jitter = %v", j)
		}
	}
	if j := s.jitter(0); j != 0 {
		t.Errorf("jitter(0) = %v", j)
	}
}
