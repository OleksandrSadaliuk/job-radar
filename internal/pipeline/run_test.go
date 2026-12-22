package pipeline

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

func hasError(run domain.Run, part string) bool {
	return slices.ContainsFunc(run.Errors, func(e string) bool { return strings.Contains(e, part) })
}

func TestAcceptance(t *testing.T) {
	jobs := fake.Jobs(40)
	for i := 4; i < 10; i++ {
		jobs[i].Title = "PHP " + jobs[i].Title
	}
	e := newEnv(source("a", jobs[:14]...), source("b", jobs[14:27]...), source("c", jobs[27:]...))
	ctx := context.Background()
	if _, err := e.store.UpsertJobs(ctx, jobs[10:]); err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs[10:] {
		if err := e.store.SetState(ctx, j.ID, domain.StateSeen); err != nil {
			t.Fatal(err)
		}
	}
	p := domain.Profile{Skills: []string{"job"}, Avoid: []string{"php"}}
	e.profile(t, p)
	e.search(t, domain.Search{Name: "all"})
	cached := domain.Score{
		JobID:    "other",
		Key:      domain.ScoreKey{ContentHash: domain.ContentHash(jobs[0]), ProfileHash: p.Hash(), Model: e.scorer.Model(), PromptVersion: e.scorer.PromptVersion()},
		Value:    90,
		ScoredAt: start.Add(-48 * time.Hour),
	}
	if err := e.store.SaveScore(ctx, cached); err != nil {
		t.Fatal(err)
	}
	run := mustRun(t, e.runner())
	if run.Fetched != 40 || run.Fresh != 10 || run.Filtered != 6 || run.Scored != 4 || run.Alerted != 4 || len(run.Errors) != 0 {
		t.Errorf("run = %+v", run)
	}
	if got := e.scorer.Calls(); got != 3 {
		t.Errorf("scorer calls = %d, want 3", got)
	}
	batches := e.notifier.Batches()
	if len(batches) != 1 || len(batches[0]) != 4 || batches[0][0].Score.Value != 100 || batches[0][3].Score.Value != 90 {
		t.Errorf("notifications = %+v", batches)
	}
	view, err := e.store.GetJob(ctx, jobs[0].ID)
	if err != nil || view.Score == nil || view.Score.Value != 90 {
		t.Errorf("cached job view = %+v err=%v", view, err)
	}
	if last := e.lastRun(t); last.Scored != 4 || last.FinishedAt.IsZero() {
		t.Errorf("stored run = %+v", last)
	}
}

func TestNoProfileStoresButDoesNotScore(t *testing.T) {
	e := newEnv(source("a", fake.Jobs(3)...))
	e.search(t, domain.Search{Name: "all"})
	run := mustRun(t, e.runner())
	if run.Fetched != 3 || run.Fresh != 3 || run.Scored != 0 || e.scorer.Calls() != 0 {
		t.Errorf("run = %+v calls=%d", run, e.scorer.Calls())
	}
	stored, _ := e.store.ListJobs(context.Background(), domain.JobFilter{})
	if len(stored) != 3 {
		t.Errorf("stored = %d, want 3", len(stored))
	}
	e.profile(t, domain.Profile{Skills: []string{"job"}})
	run = mustRun(t, e.runner())
	if run.Fresh != 0 || run.Scored != 3 || e.scorer.Calls() != 3 {
		t.Errorf("second run = %+v calls=%d", run, e.scorer.Calls())
	}
}

type excludeFilter struct{}

func (excludeFilter) Keep(_ domain.Profile, s domain.Search, j domain.Job) (bool, string) {
	title := strings.ToLower(j.Title)
	for _, term := range s.Exclude {
		if strings.Contains(title, strings.ToLower(term)) {
			return false, "excluded " + term
		}
	}
	return true, ""
}

func TestNoProfileAppliesSearchFilter(t *testing.T) {
	jobs := fake.Jobs(2)
	jobs[1].Title = "PHP Dev"
	e := newEnv(source("a", jobs...))
	e.search(t, domain.Search{Name: "all", Exclude: []string{"php"}})
	r := e.runner()
	r.d.Filter = excludeFilter{}
	run := mustRun(t, r)
	if run.Filtered != 1 || e.scorer.Calls() != 0 {
		t.Errorf("run = %+v calls=%d", run, e.scorer.Calls())
	}
	view, err := e.store.GetJob(context.Background(), jobs[1].ID)
	if err != nil || view.State != domain.StateFiltered {
		t.Errorf("view = %+v err=%v", view, err)
	}
}

func TestScorerDownStopsAfterThreeFailures(t *testing.T) {
	e := newEnv(source("a", fake.Jobs(5)...))
	e.profile(t, domain.Profile{Skills: []string{"job"}})
	e.search(t, domain.Search{Name: "all"})
	e.scorer.Err = errors.New("down")
	run := mustRun(t, e.runner())
	if got := e.scorer.Calls(); got != 3 || run.Scored != 0 || !hasError(run, "scoring stopped") {
		t.Errorf("calls=%d run=%+v", got, run)
	}
}

func TestBacklogSkipsDuplicates(t *testing.T) {
	a, b := fake.Jobs(1)[0], fake.Jobs(1)[0]
	b.ID = "other:1"
	e := newEnv(source("a", a), source("b", b))
	e.search(t, domain.Search{Name: "all"})
	mustRun(t, e.runner())
	e.profile(t, domain.Profile{Skills: []string{"job"}})
	run := mustRun(t, e.runner())
	if run.Scored != 1 || e.scorer.Calls() != 1 {
		t.Errorf("run = %+v calls=%d", run, e.scorer.Calls())
	}
}

func TestBacklogScoresJobSentBackFromFiltered(t *testing.T) {
	jobs := fake.Jobs(1)
	jobs[0].Title = "PHP Dev"
	e := newEnv(source("a", jobs...))
	e.profile(t, domain.Profile{Skills: []string{"job"}, Avoid: []string{"php"}})
	e.search(t, domain.Search{Name: "all"})
	mustRun(t, e.runner())
	ctx := context.Background()
	if err := e.store.SetState(ctx, jobs[0].ID, domain.StateNew); err != nil {
		t.Fatal(err)
	}
	run := mustRun(t, e.runner())
	view, err := e.store.GetJob(ctx, jobs[0].ID)
	if err != nil || run.Scored != 1 || e.scorer.Calls() != 1 || view.State != domain.StateNew ||
		view.Score == nil || view.Score.Key.Model == domain.PrefilterModel {
		t.Errorf("run = %+v calls=%d view=%+v err=%v", run, e.scorer.Calls(), view, err)
	}
	mustRun(t, e.runner())
	if e.scorer.Calls() != 1 {
		t.Errorf("rescored: calls=%d", e.scorer.Calls())
	}
}

func TestBacklogScoresSentBackJobAfterItWasOpened(t *testing.T) {
	jobs := fake.Jobs(1)
	jobs[0].Title = "PHP Dev"
	e := newEnv(source("a", jobs...))
	e.profile(t, domain.Profile{Skills: []string{"job"}, Avoid: []string{"php"}})
	e.search(t, domain.Search{Name: "all"})
	mustRun(t, e.runner())
	ctx := context.Background()
	for _, s := range []domain.JobState{domain.StateNew, domain.StateSeen} {
		if err := e.store.SetState(ctx, jobs[0].ID, s); err != nil {
			t.Fatal(err)
		}
	}
	run := mustRun(t, e.runner())
	view, err := e.store.GetJob(ctx, jobs[0].ID)
	if err != nil || run.Scored != 1 || e.scorer.Calls() != 1 || view.State != domain.StateSeen ||
		view.Score == nil || view.Score.Key.Model == domain.PrefilterModel {
		t.Errorf("run = %+v calls=%d view=%+v err=%v", run, e.scorer.Calls(), view, err)
	}
}

func TestFetch(t *testing.T) {
	ok := source("ok", fake.Jobs(2)...)
	bad := source("bad")
	bad.Err = errors.New("boom")
	recent := source("recent", fake.Jobs(3)...)
	recent.Meta.MinInterval = time.Hour
	e := newEnv(ok, bad, recent)
	ctx := context.Background()
	if err := e.store.MarkSourceRun(ctx, "recent", start.Add(-10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	e.search(t, domain.Search{Name: "all"})
	e.search(t, domain.Search{Name: "picked", Sources: []string{"ok", "nope"}})
	if _, err := e.store.SaveSearch(ctx, domain.Search{Name: "off", Sources: []string{"bad"}}); err != nil {
		t.Fatal(err)
	}
	run := mustRun(t, e.runner())
	if len(ok.Calls()) != 2 || len(bad.Calls()) != 1 || len(recent.Calls()) != 0 {
		t.Errorf("calls ok=%d bad=%d recent=%d", len(ok.Calls()), len(bad.Calls()), len(recent.Calls()))
	}
	if run.Fetched != 4 || run.Fresh != 2 || len(run.Errors) != 2 || !hasError(run, "bad: boom") || !hasError(run, `unknown source "nope"`) {
		t.Errorf("run = %+v", run)
	}
	if last, _ := e.store.LastSourceRun(ctx, "ok"); !last.Equal(start) {
		t.Errorf("ok last run = %v", last)
	}
	if last, _ := e.store.LastSourceRun(ctx, "bad"); !last.IsZero() {
		t.Errorf("bad last run = %v", last)
	}
}

type gauge struct {
	mu          sync.Mutex
	active, top int
}

type gaugeSource struct {
	name string
	g    *gauge
}

func (g gaugeSource) Info() domain.SourceInfo { return domain.SourceInfo{Name: g.name} }

func (g gaugeSource) Search(context.Context, domain.Search) ([]domain.Job, error) {
	g.g.mu.Lock()
	g.g.active++
	g.g.top = max(g.g.top, g.g.active)
	g.g.mu.Unlock()
	time.Sleep(20 * time.Millisecond)
	g.g.mu.Lock()
	g.g.active--
	g.g.mu.Unlock()
	return nil, nil
}

func TestFetchAtMostFourAtATime(t *testing.T) {
	g := &gauge{}
	var sources []domain.Source
	for i := range 9 {
		sources = append(sources, gaugeSource{name: "s" + strconv.Itoa(i), g: g})
	}
	e := newEnv(sources...)
	e.search(t, domain.Search{Name: "all"})
	mustRun(t, e.runner())
	g.mu.Lock()
	top := g.top
	g.mu.Unlock()
	if top < 1 || top > maxParallelSources {
		t.Errorf("max concurrent = %d", top)
	}
	for i := range 9 {
		if last, _ := e.store.LastSourceRun(context.Background(), "s"+strconv.Itoa(i)); last.IsZero() {
			t.Errorf("s%d not marked", i)
		}
	}
}

func TestFilterStoresReason(t *testing.T) {
	jobs := fake.Jobs(2)
	jobs[1].Title = "PHP Dev"
	e := newEnv(source("a", jobs...))
	e.profile(t, domain.Profile{Skills: []string{"job"}, Avoid: []string{"php"}})
	e.search(t, domain.Search{Name: "all"})
	run := mustRun(t, e.runner())
	if run.Fresh != 2 || run.Filtered != 1 || run.Scored != 1 {
		t.Errorf("run = %+v", run)
	}
	ctx := context.Background()
	view, err := e.store.GetJob(ctx, jobs[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if view.State != domain.StateFiltered || view.Score == nil || view.Score.Key.Model != domain.PrefilterModel ||
		view.Score.Verdict != domain.VerdictSkip || !slices.Equal(view.Score.Reasons, []string{"avoided term php"}) {
		t.Errorf("filtered view = %+v score=%+v", view, view.Score)
	}
	if used, _ := e.store.ScoresSince(ctx, start.Add(-time.Hour)); used != 1 {
		t.Errorf("ScoresSince = %d, want 1", used)
	}
}

func TestBudget(t *testing.T) {
	tests := []struct {
		name           string
		perRun, perDay int
		usedToday      int
		want           int
	}{
		{"run cap", 2, 300, 0, 2},
		{"day cap", 50, 3, 2, 1},
		{"day spent", 50, 2, 2, 0},
		{"day overspent", 50, 1, 2, 0},
		{"run cap zero", 0, 300, 0, 0},
		{"enough", 50, 300, 0, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(source("a", fake.Jobs(5)...))
			ctx := context.Background()
			for i := range tt.usedToday {
				sc := domain.Score{JobID: "old:" + strconv.Itoa(i), Key: domain.ScoreKey{ContentHash: strconv.Itoa(i)}, ScoredAt: start.Add(-time.Hour)}
				if err := e.store.SaveScore(ctx, sc); err != nil {
					t.Fatal(err)
				}
			}
			yesterday := domain.Score{JobID: "old:y", Key: domain.ScoreKey{ContentHash: "y"}, ScoredAt: start.Add(-16 * time.Hour)}
			if err := e.store.SaveScore(ctx, yesterday); err != nil {
				t.Fatal(err)
			}
			e.settings(t, func(s *domain.Settings) { s.MaxScoresPerRun, s.MaxScoresPerDay = tt.perRun, tt.perDay })
			e.profile(t, domain.Profile{Skills: []string{"job"}})
			e.search(t, domain.Search{Name: "all"})
			run := mustRun(t, e.runner())
			if e.scorer.Calls() != tt.want || run.Scored != tt.want {
				t.Errorf("calls = %d scored = %d, want %d", e.scorer.Calls(), run.Scored, tt.want)
			}
			for i, j := range fake.Jobs(tt.want) {
				if v, _ := e.store.GetJob(ctx, j.ID); v.Score == nil {
					t.Errorf("job %d not scored, newest must go first", i+1)
				}
			}
		})
	}
}

func TestBudgetLeftoverPickedUpNextRun(t *testing.T) {
	e := newEnv(source("a", fake.Jobs(5)...))
	e.settings(t, func(s *domain.Settings) { s.MaxScoresPerRun = 2 })
	e.profile(t, domain.Profile{Skills: []string{"job"}})
	e.search(t, domain.Search{Name: "all"})
	mustRun(t, e.runner())
	e.settings(t, func(*domain.Settings) {})
	run := mustRun(t, e.runner())
	if run.Scored != 3 || e.scorer.Calls() != 5 {
		t.Errorf("run = %+v calls=%d", run, e.scorer.Calls())
	}
}

func TestQuotaStopsScoringWithoutFailing(t *testing.T) {
	e := newEnv(source("a", fake.Jobs(3)...))
	e.scorer.Err = domain.ErrQuotaExhausted
	e.profile(t, domain.Profile{Skills: []string{"job"}})
	e.search(t, domain.Search{Name: "all"})
	run := mustRun(t, e.runner())
	if run.Scored != 0 || e.scorer.Calls() != 1 || !hasError(run, "quota exhausted") {
		t.Errorf("run = %+v calls=%d", run, e.scorer.Calls())
	}
	e.scorer.Err = nil
	run = mustRun(t, e.runner())
	if run.Scored != 3 {
		t.Errorf("next run = %+v", run)
	}
}

func TestMissingKeyStopsScoringWithOneError(t *testing.T) {
	e := newEnv(source("a", fake.Jobs(3)...))
	e.scorer.Err = domain.ErrMissingKey
	e.profile(t, domain.Profile{Skills: []string{"job"}})
	e.search(t, domain.Search{Name: "all"})
	run := mustRun(t, e.runner())
	if run.Scored != 0 || e.scorer.Calls() != 1 || len(run.Errors) != 1 || !hasError(run, "no API key") {
		t.Errorf("run = %+v calls=%d", run, e.scorer.Calls())
	}
}

type valueScorer map[string]int

func (valueScorer) Model() string         { return "value" }
func (valueScorer) PromptVersion() string { return "v1" }

func (v valueScorer) Score(_ context.Context, _ domain.Profile, j domain.Job) (domain.Score, error) {
	return domain.Score{Value: v[j.ID], ScoredAt: start}, nil
}

func TestNotify(t *testing.T) {
	values := []int{95, 60, 85, 99, 80, 90, 81}
	jobs := fake.Jobs(len(values))
	scorer := valueScorer{}
	for i, j := range jobs {
		scorer[j.ID] = values[i]
	}
	for _, failing := range []bool{false, true} {
		e := newEnv(source("a", jobs...))
		if failing {
			e.notifier.Err = errors.New("no tray")
		}
		e.profile(t, domain.Profile{})
		e.search(t, domain.Search{Name: "all"})
		r := e.runner()
		r.d.Scorer = scorer
		run := mustRun(t, r)
		if failing {
			if run.Alerted != 0 || !hasError(run, "notify: no tray") {
				t.Errorf("failing run = %+v", run)
			}
			continue
		}
		batches := e.notifier.Batches()
		if len(batches) != 1 || run.Alerted != 5 {
			t.Fatalf("batches = %d alerted = %d", len(batches), run.Alerted)
		}
		var got []int
		for _, v := range batches[0] {
			got = append(got, v.Score.Value)
		}
		if !slices.Equal(got, []int{99, 95, 90, 85, 81}) {
			t.Errorf("alerted values = %v", got)
		}
	}
}

func TestNoAlertBelowThreshold(t *testing.T) {
	e := newEnv(source("a", fake.Jobs(2)...))
	e.profile(t, domain.Profile{Skills: []string{"nothing"}})
	e.search(t, domain.Search{Name: "all"})
	run := mustRun(t, e.runner())
	if run.Scored != 2 || run.Alerted != 0 || len(e.notifier.Batches()) != 0 {
		t.Errorf("run = %+v", run)
	}
}

type cancelSource struct{ cancel context.CancelFunc }

func (cancelSource) Info() domain.SourceInfo { return domain.SourceInfo{Name: "cancel"} }

func (c cancelSource) Search(ctx context.Context, _ domain.Search) ([]domain.Job, error) {
	c.cancel()
	return nil, ctx.Err()
}

func TestCancelMidRunStillFinishes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e := newEnv(cancelSource{cancel: cancel})
	e.search(t, domain.Search{Name: "all"})
	_, err := e.runner().RunNow(ctx, "test")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	last := e.lastRun(t)
	if last.FinishedAt.IsZero() || !hasError(last, "context canceled") {
		t.Errorf("stored run = %+v", last)
	}
}

func TestSetSourcesAppliesToTheNextRun(t *testing.T) {
	e := newEnv(source("a", fake.Jobs(1)...))
	e.search(t, domain.Search{Name: "all"})
	r := e.runner()
	r.SetSources([]domain.Source{source("b", fake.Jobs(3)...)})
	if run := mustRun(t, r); run.Fetched != 3 {
		t.Errorf("fetched %d, want 3 from the new source", run.Fetched)
	}
}
