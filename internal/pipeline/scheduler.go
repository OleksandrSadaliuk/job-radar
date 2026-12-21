package pipeline

import (
	"context"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Scheduler struct {
	clock  domain.Clock
	log    *slog.Logger
	after  func(time.Duration) <-chan time.Time
	jitter func(time.Duration) time.Duration
	first  time.Duration

	mu     sync.Mutex
	paused bool
	next   time.Time
}

func NewScheduler(clock domain.Clock, log *slog.Logger) *Scheduler {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Scheduler{
		clock: clock,
		log:   log,
		after: time.After,
		jitter: func(d time.Duration) time.Duration {
			if d <= 0 {
				return 0
			}
			return rand.N(d)
		},
		first: time.Minute,
	}
}

func (s *Scheduler) Start(ctx context.Context, r domain.Runner, settings func() domain.Settings) {
	go s.loop(ctx, r, settings)
}

func (s *Scheduler) loop(ctx context.Context, r domain.Runner, settings func() domain.Settings) {
	wait := s.first
	for {
		s.mu.Lock()
		s.next = s.clock.Now().Add(wait)
		s.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-s.after(wait):
		}
		if !s.Paused() && !r.Running() {
			if _, err := r.RunNow(ctx, "schedule"); err != nil {
				s.log.Warn("scheduled run failed", "err", err)
			}
		}
		interval := settings().Interval
		if interval <= 0 {
			interval = domain.DefaultSettings().Interval
		}
		wait = interval + s.jitter(interval/10)
	}
}

func (s *Scheduler) Pause()  { s.setPaused(true) }
func (s *Scheduler) Resume() { s.setPaused(false) }

func (s *Scheduler) setPaused(p bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.paused = p
}

func (s *Scheduler) Paused() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused
}

func (s *Scheduler) NextAt() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.next
}
