package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Runner struct {
	Result domain.Run
	Err    error
	Busy   bool

	mu       sync.Mutex
	triggers []string
}

var _ domain.Runner = (*Runner)(nil)

func (r *Runner) RunNow(ctx context.Context, trigger string) (domain.Run, error) {
	if err := ctx.Err(); err != nil {
		return domain.Run{}, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.triggers = append(r.triggers, trigger)
	if r.Err != nil {
		return domain.Run{}, r.Err
	}
	run := r.Result
	run.Trigger = trigger
	return run, nil
}

func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.Busy
}

func (r *Runner) Triggers() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.triggers)
}
