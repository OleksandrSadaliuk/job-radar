package pipeline

import (
	"context"
	"errors"
	"testing"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

type blockingStore struct {
	*fake.Store
	entered chan struct{}
	release chan struct{}
}

func (b *blockingStore) GetSettings(ctx context.Context) (domain.Settings, error) {
	close(b.entered)
	<-b.release
	return b.Store.GetSettings(ctx)
}

func TestRunNowRejectsConcurrentRun(t *testing.T) {
	e := newEnv()
	store := &blockingStore{Store: e.store, entered: make(chan struct{}), release: make(chan struct{})}
	r := New(Deps{Store: store, Filter: fake.Filter{}, Scorer: e.scorer, Notifier: e.notifier, Clock: e.clock})
	done := make(chan error)
	go func() {
		_, err := r.RunNow(context.Background(), "first")
		done <- err
	}()
	<-store.entered
	if !r.Running() {
		t.Error("Running() = false during a run")
	}
	if _, err := r.RunNow(context.Background(), "second"); !errors.Is(err, ErrRunning) {
		t.Errorf("second RunNow err = %v, want ErrRunning", err)
	}
	close(store.release)
	if err := <-done; err != nil {
		t.Fatalf("first RunNow: %v", err)
	}
	if r.Running() {
		t.Error("Running() = true after the run")
	}
	runs, _ := e.store.ListRuns(context.Background(), 0)
	if len(runs) != 1 || runs[0].Trigger != "first" || runs[0].FinishedAt.IsZero() {
		t.Errorf("runs = %+v", runs)
	}
}
