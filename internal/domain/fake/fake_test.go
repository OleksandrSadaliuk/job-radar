package fake

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var start = time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

func TestJobs(t *testing.T) {
	tests := []struct {
		name string
		n    int
		want int
	}{
		{"zero", 0, 0},
		{"negative", -3, 0},
		{"five", 5, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Jobs(tt.n)
			if len(got) != tt.want {
				t.Fatalf("len = %d, want %d", len(got), tt.want)
			}
			ids := map[string]bool{}
			keys := map[string]bool{}
			for _, j := range got {
				ids[j.ID] = true
				keys[domain.DedupeKey(j)] = true
			}
			if len(ids) != tt.want || len(keys) != tt.want {
				t.Errorf("ids %d keys %d, want %d each", len(ids), len(keys), tt.want)
			}
		})
	}
}

func TestJobsDeterministic(t *testing.T) {
	if !slices.EqualFunc(Jobs(4), Jobs(4), func(a, b domain.Job) bool { return a.ID == b.ID && a.PostedAt.Equal(b.PostedAt) }) {
		t.Error("Jobs not deterministic")
	}
}

func TestClock(t *testing.T) {
	c := NewClock(start)
	tests := []struct {
		name string
		act  func()
		want time.Time
	}{
		{"initial", func() {}, start},
		{"advance", func() { c.Advance(time.Hour) }, start.Add(time.Hour)},
		{"set", func() { c.Set(start.Add(48 * time.Hour)) }, start.Add(48 * time.Hour)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.act()
			if got := c.Now(); !got.Equal(tt.want) {
				t.Errorf("Now = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestSource(t *testing.T) {
	boom := errors.New("boom")
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name    string
		src     *Source
		ctx     context.Context
		wantLen int
		wantErr error
	}{
		{"returns items", &Source{Items: Jobs(3)}, context.Background(), 3, nil},
		{"error", &Source{Items: Jobs(3), Err: boom}, context.Background(), 0, boom},
		{"cancelled", &Source{Items: Jobs(3)}, cancelled, 0, context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.src.Search(tt.ctx, domain.Search{Name: "q"})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if len(got) != tt.wantLen {
				t.Errorf("len = %d, want %d", len(got), tt.wantLen)
			}
		})
	}
}

func TestSourceRecordsCallsAndInfo(t *testing.T) {
	src := &Source{Meta: domain.SourceInfo{Name: "fake", MinInterval: time.Hour}}
	_, _ = src.Search(context.Background(), domain.Search{Name: "a"})
	_, _ = src.Search(context.Background(), domain.Search{Name: "b"})
	calls := src.Calls()
	if len(calls) != 2 || calls[0].Name != "a" || calls[1].Name != "b" {
		t.Errorf("calls = %+v", calls)
	}
	if src.Info().Name != "fake" || src.Info().MinInterval != time.Hour {
		t.Errorf("info = %+v", src.Info())
	}
}

func TestSourceReturnsCopies(t *testing.T) {
	src := &Source{Items: Jobs(1)}
	got, _ := src.Search(context.Background(), domain.Search{})
	got[0].Tags[0] = "mutated"
	again, _ := src.Search(context.Background(), domain.Search{})
	if again[0].Tags[0] == "mutated" {
		t.Error("source leaked internal slice")
	}
}

func TestFilter(t *testing.T) {
	job := domain.Job{Title: "Senior PHP Developer", Company: "Acme"}
	tests := []struct {
		name     string
		profile  domain.Profile
		wantKeep bool
		wantWhy  bool
	}{
		{"empty profile keeps", domain.Profile{}, true, false},
		{"avoided company", domain.Profile{AvoidCompanies: []string{"ACME"}}, false, true},
		{"avoided term", domain.Profile{Avoid: []string{"php"}}, false, true},
		{"unrelated avoid", domain.Profile{Avoid: []string{"cobol"}, AvoidCompanies: []string{"Other"}}, true, false},
		{"empty avoid term ignored", domain.Profile{Avoid: []string{""}}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keep, why := Filter{}.Keep(tt.profile, domain.Search{}, job)
			if keep != tt.wantKeep || (why != "") != tt.wantWhy {
				t.Errorf("Keep = %v %q", keep, why)
			}
		})
	}
}

func TestScorer(t *testing.T) {
	profile := domain.Profile{Skills: []string{"Go", "SQL", "Rust", "Kafka"}}
	tests := []struct {
		name        string
		profile     domain.Profile
		job         domain.Job
		wantValue   int
		wantVerdict domain.Verdict
		wantMatched []string
	}{
		{"all", profile, domain.Job{Title: "go sql rust kafka"}, 100, domain.VerdictStrong, []string{"Go", "SQL", "Rust", "Kafka"}},
		{"half in description", profile, domain.Job{Description: "We use GO and sql"}, 50, domain.VerdictMaybe, []string{"Go", "SQL"}},
		{"tag counts", profile, domain.Job{Tags: []string{"kafka"}}, 25, domain.VerdictSkip, []string{"Kafka"}},
		{"none", profile, domain.Job{Title: "cook"}, 0, domain.VerdictSkip, nil},
		{"no skills", domain.Profile{}, domain.Job{Title: "go"}, 0, domain.VerdictSkip, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sc := &Scorer{}
			got, err := sc.Score(context.Background(), tt.profile, tt.job)
			if err != nil {
				t.Fatal(err)
			}
			if got.Value != tt.wantValue || got.Verdict != tt.wantVerdict {
				t.Errorf("value %d verdict %s, want %d %s", got.Value, got.Verdict, tt.wantValue, tt.wantVerdict)
			}
			if !slices.Equal(got.Matched, tt.wantMatched) {
				t.Errorf("matched = %v, want %v", got.Matched, tt.wantMatched)
			}
			if len(got.Matched)+len(got.Missing) != len(tt.profile.Skills) {
				t.Errorf("matched+missing = %d, want %d", len(got.Matched)+len(got.Missing), len(tt.profile.Skills))
			}
		})
	}
}

func TestScorerKeyAndCalls(t *testing.T) {
	clock := NewClock(start)
	sc := &Scorer{ModelName: "m", Version: "p9", Clock: clock}
	p := domain.Profile{Skills: []string{"go"}}
	j := Jobs(1)[0]
	got, err := sc.Score(context.Background(), p, j)
	if err != nil {
		t.Fatal(err)
	}
	want := domain.ScoreKey{ContentHash: domain.ContentHash(j), ProfileHash: p.Hash(), Model: "m", PromptVersion: "p9"}
	if got.Key != want || got.JobID != j.ID || !got.ScoredAt.Equal(start) {
		t.Errorf("score = %+v", got)
	}
	if sc.Calls() != 1 || sc.Model() != "m" || sc.PromptVersion() != "p9" {
		t.Errorf("calls %d model %s version %s", sc.Calls(), sc.Model(), sc.PromptVersion())
	}
	if (&Scorer{}).Model() != "fake-model" || (&Scorer{}).PromptVersion() != "v1" {
		t.Error("defaults wrong")
	}
}

func TestScorerErrors(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name string
		sc   *Scorer
		ctx  context.Context
		want error
	}{
		{"configured", &Scorer{Err: domain.ErrQuotaExhausted}, context.Background(), domain.ErrQuotaExhausted},
		{"cancelled", &Scorer{}, cancelled, context.Canceled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.sc.Score(tt.ctx, domain.Profile{}, domain.Job{}); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestNotifier(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name        string
		notifier    *Notifier
		wantErr     error
		wantBatches int
	}{
		{"records", &Notifier{}, nil, 1},
		{"error not recorded", &Notifier{Err: boom}, boom, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.notifier.Notify(context.Background(), []domain.JobView{{Job: Jobs(1)[0]}})
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v", err)
			}
			if got := len(tt.notifier.Batches()); got != tt.wantBatches {
				t.Errorf("batches = %d, want %d", got, tt.wantBatches)
			}
		})
	}
}

func TestRunner(t *testing.T) {
	boom := errors.New("boom")
	tests := []struct {
		name    string
		runner  *Runner
		wantErr error
		busy    bool
	}{
		{"ok", &Runner{Result: domain.Run{Fetched: 7}}, nil, false},
		{"error", &Runner{Err: boom}, boom, false},
		{"busy", &Runner{Busy: true}, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			run, err := tt.runner.RunNow(context.Background(), "manual")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v", err)
			}
			if err == nil && (run.Trigger != "manual" || run.Fetched != tt.runner.Result.Fetched) {
				t.Errorf("run = %+v", run)
			}
			if tt.runner.Running() != tt.busy {
				t.Errorf("Running = %v", tt.runner.Running())
			}
			if got := tt.runner.Triggers(); len(got) != 1 || got[0] != "manual" {
				t.Errorf("triggers = %v", got)
			}
		})
	}
}

func TestStoreConcurrentUse(t *testing.T) {
	st := NewStore()
	ctx := context.Background()
	var wg sync.WaitGroup
	for w := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 25 {
				j := Jobs(1)[0]
				j.ID = fmt.Sprintf("w%d:%d", w, i)
				j.Company = j.ID
				if _, err := st.UpsertJobs(ctx, []domain.Job{j}); err != nil {
					t.Error(err)
				}
				_, _ = st.ListJobs(ctx, domain.JobFilter{})
				_ = st.SaveScore(ctx, domain.Score{JobID: j.ID, Key: domain.ScoreKey{Model: "m"}})
			}
		}()
	}
	wg.Wait()
	all, err := st.ListJobs(ctx, domain.JobFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 200 {
		t.Errorf("jobs = %d, want 200", len(all))
	}
}

func TestStoreReturnsCopies(t *testing.T) {
	st := NewStore()
	ctx := context.Background()
	jobs := Jobs(1)
	_, _ = st.UpsertJobs(ctx, jobs)
	jobs[0].Tags[0] = "mutated"
	view, _ := st.GetJob(ctx, jobs[0].ID)
	if view.Job.Tags[0] == "mutated" {
		t.Error("store aliases caller slice")
	}
}

func TestScorerWithoutClockSetsScoredAt(t *testing.T) {
	sc := &Scorer{}
	got, err := sc.Score(context.Background(), domain.Profile{Skills: []string{"go"}}, Jobs(1)[0])
	if err != nil {
		t.Fatal(err)
	}
	if got.ScoredAt.IsZero() {
		t.Error("ScoredAt is zero")
	}
}
