package pipeline

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	maxAlerts        = 5
	maxScoreFailures = 3
)

func (r *Runner) score(ctx context.Context, run *domain.Run, st domain.Settings, p domain.Profile, jobs []domain.Job) ([]domain.JobView, error) {
	slices.SortStableFunc(jobs, func(a, b domain.Job) int { return b.PostedAt.Compare(a.PostedAt) })
	now := r.d.Clock.Now()
	used, err := r.d.Store.ScoresSince(ctx, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()))
	if err != nil {
		return nil, err
	}
	budget := min(st.MaxScoresPerRun, st.MaxScoresPerDay-used)
	profileHash := p.Hash()
	var out []domain.JobView
	failures := 0
	for _, j := range jobs {
		key := domain.ScoreKey{
			ContentHash:   domain.ContentHash(j),
			ProfileHash:   profileHash,
			Model:         r.d.Scorer.Model(),
			PromptVersion: r.d.Scorer.PromptVersion(),
		}
		sc, hit, err := r.d.Store.CachedScore(ctx, key)
		if err != nil {
			return out, err
		}
		if !hit {
			if budget <= 0 {
				continue
			}
			budget--
			sc, err = r.d.Scorer.Score(ctx, p, j)
			switch {
			case errors.Is(err, domain.ErrQuotaExhausted):
				run.Errors = append(run.Errors, "scoring paused: quota exhausted")
				budget = 0
				continue
			case errors.Is(err, domain.ErrMissingKey):
				run.Errors = append(run.Errors, "scoring off: no API key")
				budget = 0
				continue
			case ctx.Err() != nil:
				return out, ctx.Err()
			case err != nil:
				run.Errors = append(run.Errors, fmt.Sprintf("score %s: %v", j.ID, err))
				failures++
				if failures >= maxScoreFailures {
					run.Errors = append(run.Errors, fmt.Sprintf("scoring stopped after %d failures", maxScoreFailures))
					budget = 0
				}
				continue
			}
			failures = 0
		}
		sc.JobID, sc.Key = j.ID, key
		if err := r.d.Store.SaveScore(ctx, sc); err != nil {
			return out, err
		}
		run.Scored++
		out = append(out, domain.JobView{Job: j, Score: &sc, State: domain.StateNew})
	}
	return out, nil
}

func (r *Runner) notify(ctx context.Context, run *domain.Run, st domain.Settings, views []domain.JobView) {
	var hits []domain.JobView
	for _, v := range views {
		if v.Score.Value >= st.AlertMinScore {
			hits = append(hits, v)
		}
	}
	if len(hits) == 0 {
		return
	}
	slices.SortStableFunc(hits, func(a, b domain.JobView) int { return cmp.Compare(b.Score.Value, a.Score.Value) })
	hits = hits[:min(maxAlerts, len(hits))]
	if err := r.d.Notifier.Notify(ctx, hits); err != nil {
		run.Errors = append(run.Errors, fmt.Sprintf("notify: %v", err))
		return
	}
	run.Alerted = len(hits)
}
