package pipeline

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync/atomic"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var ErrRunning = errors.New("run already in progress")

type Deps struct {
	Store    domain.Store
	Sources  []domain.Source
	Filter   domain.Filter
	Scorer   domain.Scorer
	Notifier domain.Notifier
	Clock    domain.Clock
	Log      *slog.Logger
}

type Runner struct {
	d       Deps
	sources atomic.Pointer[[]domain.Source]
	running atomic.Bool
}

var _ domain.Runner = (*Runner)(nil)

func New(d Deps) *Runner {
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	r := &Runner{d: d}
	r.SetSources(d.Sources)
	return r
}

func (r *Runner) SetSources(sources []domain.Source) { r.sources.Store(&sources) }

func (r *Runner) Running() bool { return r.running.Load() }

func (r *Runner) RunNow(ctx context.Context, trigger string) (domain.Run, error) {
	if !r.running.CompareAndSwap(false, true) {
		return domain.Run{}, ErrRunning
	}
	defer r.running.Store(false)
	id, err := r.d.Store.StartRun(ctx, trigger)
	if err != nil {
		return domain.Run{}, err
	}
	run := domain.Run{ID: id, Trigger: trigger, StartedAt: r.d.Clock.Now()}
	err = r.execute(ctx, &run)
	if err != nil {
		run.Errors = append(run.Errors, err.Error())
	}
	run.FinishedAt = r.d.Clock.Now()
	if ferr := r.d.Store.FinishRun(context.WithoutCancel(ctx), run); ferr != nil {
		err = errors.Join(err, ferr)
	}
	r.d.Log.Info("run finished", "id", run.ID, "trigger", trigger,
		"fetched", run.Fetched, "fresh", run.Fresh, "filtered", run.Filtered,
		"scored", run.Scored, "alerted", run.Alerted, "errors", len(run.Errors))
	return run, err
}

func (r *Runner) execute(ctx context.Context, run *domain.Run) error {
	settings, err := r.d.Store.GetSettings(ctx)
	if err != nil {
		return err
	}
	profile, err := r.d.Store.GetProfile(ctx)
	hasProfile := err == nil
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	searches, err := r.d.Store.ListSearches(ctx)
	if err != nil {
		return err
	}
	searches = slices.DeleteFunc(searches, func(s domain.Search) bool { return !s.Enabled })
	batches := r.fetch(ctx, run, searches)
	if err := ctx.Err(); err != nil {
		return err
	}
	fresh, err := r.storeJobs(ctx, run, batches)
	if err != nil {
		return err
	}
	if !hasProfile {
		_, err = r.filter(ctx, run, profile, fresh)
		return err
	}
	backlog, err := r.backlog(ctx, fresh)
	if err != nil {
		return err
	}
	kept, err := r.filter(ctx, run, profile, append(fresh, backlog...))
	if err != nil {
		return err
	}
	views, err := r.score(ctx, run, settings, profile, kept)
	if err != nil {
		return err
	}
	r.notify(ctx, run, settings, views)
	return nil
}
