package source

import (
	"sync"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type FeedCache struct {
	mu   sync.Mutex
	at   time.Time
	jobs []domain.Job

	failAt  time.Time
	failErr error
}

func (c *FeedCache) Get(now time.Time, ttl time.Duration, fetch func() ([]domain.Job, error)) ([]domain.Job, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.at.IsZero() && now.Sub(c.at) < ttl {
		return c.jobs, nil
	}
	if c.failErr != nil && now.Sub(c.failAt) < ttl {
		return nil, c.failErr
	}
	jobs, err := fetch()
	if err != nil {
		c.failAt = now
		c.failErr = err
		return nil, err
	}
	c.failErr = nil
	c.at = now
	c.jobs = jobs
	return jobs, nil
}
