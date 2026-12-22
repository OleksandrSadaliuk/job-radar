package pipeline

import (
	"context"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const prefilterVersion = "rules1"

type candidate struct {
	search   domain.Search
	job      domain.Job
	restored bool
}

func (r *Runner) storeJobs(ctx context.Context, run *domain.Run, batches []batch) ([]candidate, error) {
	var out []candidate
	for _, b := range batches {
		if len(b.jobs) == 0 {
			continue
		}
		fresh, err := r.d.Store.UpsertJobs(ctx, b.jobs)
		if err != nil {
			return nil, err
		}
		run.Fresh += len(fresh)
		for _, j := range fresh {
			out = append(out, candidate{search: b.search, job: j})
		}
	}
	return out, nil
}

func (r *Runner) backlog(ctx context.Context, fresh []candidate) ([]candidate, error) {
	all, err := r.d.Store.ListJobs(ctx, domain.JobFilter{})
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{}
	for _, c := range fresh {
		taken[domain.DedupeKey(c.job)] = true
	}
	for _, v := range all {
		if !pending(v) {
			taken[domain.DedupeKey(v.Job)] = true
		}
	}
	var out []candidate
	for _, v := range all {
		key := domain.DedupeKey(v.Job)
		if !taken[key] {
			taken[key] = true
			out = append(out, candidate{job: v.Job, restored: restored(v)})
		}
	}
	return out, nil
}

func pending(v domain.JobView) bool {
	if restored(v) {
		return v.State == domain.StateNew || v.State == domain.StateSeen
	}
	return v.Score == nil && v.State == domain.StateNew
}

func restored(v domain.JobView) bool {
	return v.Score != nil && v.Score.Key.Model == domain.PrefilterModel
}

func (r *Runner) filter(ctx context.Context, run *domain.Run, p domain.Profile, cands []candidate) ([]domain.Job, error) {
	var kept []domain.Job
	for _, c := range cands {
		ok, reason := r.d.Filter.Keep(p, c.search, c.job)
		if ok || c.restored {
			kept = append(kept, c.job)
			continue
		}
		run.Filtered++
		if err := r.d.Store.SetState(ctx, c.job.ID, domain.StateFiltered); err != nil {
			return nil, err
		}
		err := r.d.Store.SaveScore(ctx, domain.Score{
			JobID: c.job.ID,
			Key: domain.ScoreKey{
				ContentHash:   domain.ContentHash(c.job),
				ProfileHash:   p.Hash(),
				Model:         domain.PrefilterModel,
				PromptVersion: prefilterVersion,
			},
			Verdict:  domain.VerdictSkip,
			Reasons:  []string{reason},
			ScoredAt: r.d.Clock.Now(),
		})
		if err != nil {
			return nil, err
		}
	}
	return kept, nil
}
