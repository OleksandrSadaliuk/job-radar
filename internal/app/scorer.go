package app

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/pipeline"
	"github.com/OleksandrSadaliuk/job-radar/internal/score/gemini"
)

type disabledScorer struct{}

func (disabledScorer) Model() string         { return "" }
func (disabledScorer) PromptVersion() string { return "" }

func (disabledScorer) Score(context.Context, domain.Profile, domain.Job) (domain.Score, error) {
	return domain.Score{}, domain.ErrMissingKey
}

type liveScorer struct {
	mu    sync.RWMutex
	cur   domain.Scorer
	build func(model string) (domain.Scorer, error)
	log   *slog.Logger
}

func newLiveScorer(override domain.Scorer, log *slog.Logger) *liveScorer {
	if override != nil {
		return &liveScorer{cur: override, log: log}
	}
	l := &liveScorer{build: func(model string) (domain.Scorer, error) {
		return gemini.New(gemini.Options{Model: model, Logger: log})
	}, log: log}
	l.cur = l.first()
	return l
}

func (l *liveScorer) first() domain.Scorer {
	s, err := l.build("")
	if err != nil {
		if !errors.Is(err, domain.ErrMissingKey) {
			l.log.Error("scorer disabled", "err", err)
		}
		return disabledScorer{}
	}
	return s
}

func (l *liveScorer) off() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, off := l.cur.(disabledScorer)
	return off
}

func (l *liveScorer) use(model string) {
	if l.build == nil || model == "" || l.off() || l.Model() == model {
		return
	}
	s, err := l.build(model)
	if err != nil {
		l.log.Warn("keep scorer model", "model", l.Model(), "want", model, "err", err)
		return
	}
	l.mu.Lock()
	l.cur = s
	l.mu.Unlock()
}

func (l *liveScorer) reload() {
	if l.build == nil {
		return
	}
	s, err := l.build(l.Model())
	if err != nil {
		l.log.Warn("scorer not reloaded", "err", err)
		return
	}
	l.mu.Lock()
	l.cur = s
	l.mu.Unlock()
}

func (l *liveScorer) get() domain.Scorer {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.cur
}

func (l *liveScorer) Model() string         { return l.get().Model() }
func (l *liveScorer) PromptVersion() string { return l.get().PromptVersion() }

func (l *liveScorer) Score(ctx context.Context, p domain.Profile, j domain.Job) (domain.Score, error) {
	return l.get().Score(ctx, p, j)
}

type modelRunner struct {
	*pipeline.Runner
	store  domain.SettingsStore
	scorer *liveScorer
}

func (r modelRunner) RunNow(ctx context.Context, trigger string) (domain.Run, error) {
	if !r.Running() {
		if st, err := r.store.GetSettings(ctx); err == nil {
			r.scorer.use(st.Model)
		}
	}
	return r.Runner.RunNow(ctx, trigger)
}
