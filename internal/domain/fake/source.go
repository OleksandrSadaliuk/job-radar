package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Source struct {
	Meta  domain.SourceInfo
	Items []domain.Job
	Err   error

	mu    sync.Mutex
	calls []domain.Search
}

var _ domain.Source = (*Source)(nil)

func (s *Source) Info() domain.SourceInfo { return s.Meta }

func (s *Source) Search(ctx context.Context, search domain.Search) ([]domain.Job, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, search)
	if s.Err != nil {
		return nil, s.Err
	}
	out := make([]domain.Job, len(s.Items))
	for i, j := range s.Items {
		out[i] = cloneJob(j)
	}
	return out, nil
}

func (s *Source) Calls() []domain.Search {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}
