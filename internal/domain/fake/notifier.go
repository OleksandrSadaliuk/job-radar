package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Notifier struct {
	Err error

	mu      sync.Mutex
	batches [][]domain.JobView
}

var _ domain.Notifier = (*Notifier)(nil)

func (n *Notifier) Notify(_ context.Context, matches []domain.JobView) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.Err != nil {
		return n.Err
	}
	n.batches = append(n.batches, slices.Clone(matches))
	return nil
}

func (n *Notifier) Batches() [][]domain.JobView {
	n.mu.Lock()
	defer n.mu.Unlock()
	return slices.Clone(n.batches)
}
