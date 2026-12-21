package gemini

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

func newPacer(clock *fake.Clock, interval time.Duration, dailyCap int) (*pacer, *[]time.Duration) {
	var slept []time.Duration
	return &pacer{
		clock:    clock,
		interval: interval,
		dailyCap: dailyCap,
		sleep: func(_ context.Context, d time.Duration) error {
			slept = append(slept, d)
			clock.Advance(d)
			return nil
		},
	}, &slept
}

func TestPacerKeepsInterval(t *testing.T) {
	clock := fake.NewClock(time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	p, slept := newPacer(clock, 4*time.Second, 0)
	ctx := context.Background()
	for range 3 {
		if err := p.wait(ctx); err != nil {
			t.Fatal(err)
		}
	}
	clock.Advance(10 * time.Second)
	if err := p.wait(ctx); err != nil {
		t.Fatal(err)
	}
	if len(*slept) != 2 || (*slept)[0] != 4*time.Second || (*slept)[1] != 4*time.Second {
		t.Fatalf("slept %v", *slept)
	}
}

func TestPacerDailyCapResetsAtPacificMidnight(t *testing.T) {
	clock := fake.NewClock(time.Date(2026, 12, 21, 7, 0, 0, 0, time.UTC))
	p, _ := newPacer(clock, 0, 2)
	ctx := context.Background()
	for range 2 {
		if err := p.wait(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.wait(ctx); !errors.Is(err, domain.ErrQuotaExhausted) {
		t.Fatalf("err = %v", err)
	}
	clock.Set(time.Date(2026, 12, 21, 7, 59, 0, 0, time.UTC))
	if err := p.wait(ctx); !errors.Is(err, domain.ErrQuotaExhausted) {
		t.Fatalf("before Pacific midnight err = %v", err)
	}
	clock.Set(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	if err := p.wait(ctx); err != nil {
		t.Fatalf("after Pacific midnight err = %v", err)
	}
}

func TestPacerSleepError(t *testing.T) {
	clock := fake.NewClock(time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	p := &pacer{clock: clock, interval: time.Second, sleep: timerSleep}
	if err := p.wait(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p.wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}
