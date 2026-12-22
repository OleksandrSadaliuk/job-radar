package pipeline

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	maxParallelSources = 4
	sourceTimeout      = 60 * time.Second
)

type batch struct {
	search domain.Search
	jobs   []domain.Job
}

type call struct {
	search int
	source domain.Source
	jobs   []domain.Job
	err    error
}

func (r *Runner) fetch(ctx context.Context, run *domain.Run, searches []domain.Search) []batch {
	calls := r.plan(ctx, run, searches)
	sem := make(chan struct{}, maxParallelSources)
	var wg sync.WaitGroup
	for i := range calls {
		c := &calls[i]
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, sourceTimeout)
			defer cancel()
			c.jobs, c.err = c.source.Search(cctx, searches[c.search])
		})
	}
	wg.Wait()
	batches := make([]batch, len(searches))
	for i, s := range searches {
		batches[i].search = s
	}
	for _, c := range calls {
		name := c.source.Info().Name
		if c.err != nil {
			run.Errors = append(run.Errors, fmt.Sprintf("%s: %v", name, c.err))
			continue
		}
		run.Fetched += len(c.jobs)
		batches[c.search].jobs = append(batches[c.search].jobs, c.jobs...)
		if err := r.d.Store.MarkSourceRun(ctx, name, r.d.Clock.Now()); err != nil {
			run.Errors = append(run.Errors, fmt.Sprintf("%s: mark run: %v", name, err))
		}
	}
	return batches
}

func (r *Runner) plan(ctx context.Context, run *domain.Run, searches []domain.Search) []call {
	byName := map[string]domain.Source{}
	for _, s := range *r.sources.Load() {
		byName[s.Info().Name] = s
	}
	all := make([]string, 0, len(byName))
	due := map[string]bool{}
	for name, s := range byName {
		all = append(all, name)
		last, err := r.d.Store.LastSourceRun(ctx, name)
		if err != nil {
			run.Errors = append(run.Errors, fmt.Sprintf("%s: last run: %v", name, err))
			continue
		}
		due[name] = last.IsZero() || r.d.Clock.Now().Sub(last) >= s.Info().MinInterval
	}
	slices.Sort(all)
	var calls []call
	for i, s := range searches {
		names := s.Sources
		if len(names) == 0 {
			names = all
		}
		for _, name := range names {
			src, ok := byName[name]
			if !ok {
				run.Errors = append(run.Errors, fmt.Sprintf("search %q: unknown source %q", s.Name, name))
				continue
			}
			if due[name] {
				calls = append(calls, call{search: i, source: src})
			}
		}
	}
	return calls
}
