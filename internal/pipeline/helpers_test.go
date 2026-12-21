package pipeline

import (
	"context"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

var start = time.Date(2026, 1, 1, 15, 0, 0, 0, time.UTC)

type env struct {
	clock    *fake.Clock
	store    *fake.Store
	scorer   *fake.Scorer
	notifier *fake.Notifier
	sources  []domain.Source
}

func newEnv(sources ...domain.Source) *env {
	clock := fake.NewClock(start)
	store := fake.NewStore()
	store.Clock = clock
	return &env{
		clock:    clock,
		store:    store,
		scorer:   &fake.Scorer{Clock: clock},
		notifier: &fake.Notifier{},
		sources:  sources,
	}
}

func (e *env) runner() *Runner {
	return New(Deps{
		Store:    e.store,
		Sources:  e.sources,
		Filter:   fake.Filter{},
		Scorer:   e.scorer,
		Notifier: e.notifier,
		Clock:    e.clock,
	})
}

func (e *env) search(t *testing.T, s domain.Search) {
	t.Helper()
	s.Enabled = true
	if _, err := e.store.SaveSearch(context.Background(), s); err != nil {
		t.Fatal(err)
	}
}

func (e *env) profile(t *testing.T, p domain.Profile) {
	t.Helper()
	if err := e.store.SaveProfile(context.Background(), p); err != nil {
		t.Fatal(err)
	}
}

func (e *env) settings(t *testing.T, mutate func(*domain.Settings)) {
	t.Helper()
	st := domain.DefaultSettings()
	mutate(&st)
	if err := e.store.SaveSettings(context.Background(), st); err != nil {
		t.Fatal(err)
	}
}

func (e *env) lastRun(t *testing.T) domain.Run {
	t.Helper()
	runs, err := e.store.ListRuns(context.Background(), 1)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %v err=%v", runs, err)
	}
	return runs[0]
}

func source(name string, jobs ...domain.Job) *fake.Source {
	for i := range jobs {
		jobs[i].Source = name
	}
	return &fake.Source{Meta: domain.SourceInfo{Name: name}, Items: jobs}
}

func mustRun(t *testing.T, r *Runner) domain.Run {
	t.Helper()
	run, err := r.RunNow(context.Background(), "test")
	if err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	return run
}
