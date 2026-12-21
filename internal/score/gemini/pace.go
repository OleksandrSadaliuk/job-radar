package gemini

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var quotaZone = loadQuotaZone()

func loadQuotaZone() *time.Location {
	if loc, err := time.LoadLocation("America/Los_Angeles"); err == nil {
		return loc
	}
	return time.FixedZone("PST", -8*60*60)
}

type pacer struct {
	clock    domain.Clock
	sleep    func(context.Context, time.Duration) error
	interval time.Duration
	dailyCap int

	mu    sync.Mutex
	last  time.Time
	day   string
	count int
}

func (p *pacer) wait(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.clock.Now()
	if day := now.In(quotaZone).Format(time.DateOnly); day != p.day {
		p.day, p.count = day, 0
	}
	if p.dailyCap > 0 && p.count >= p.dailyCap {
		return fmt.Errorf("gemini: daily cap of %d calls reached: %w", p.dailyCap, domain.ErrQuotaExhausted)
	}
	if !p.last.IsZero() {
		if d := p.last.Add(p.interval).Sub(now); d > 0 {
			if err := p.sleep(ctx, d); err != nil {
				return err
			}
		}
	}
	p.last = p.clock.Now()
	p.count++
	return nil
}
