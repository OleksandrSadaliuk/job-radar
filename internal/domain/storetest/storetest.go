package storetest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var base = time.Date(2026, 5, 10, 8, 0, 0, 0, time.UTC)

func Run(t *testing.T, open func(t *testing.T) domain.Store) {
	t.Helper()
	cases := []struct {
		name string
		run  func(t *testing.T, s domain.Store)
	}{
		{"UpsertJobsFreshByID", upsertFreshByID},
		{"UpsertJobsFreshByDedupeKey", upsertFreshByDedupeKey},
		{"UpsertJobsDuplicatesInBatch", upsertDuplicatesInBatch},
		{"UpsertJobsKeepsInputOrder", upsertKeepsOrder},
		{"UpsertJobsKeepsStateOnReupsert", upsertKeepsState},
		{"UpsertJobsUpdatesFields", upsertUpdatesFields},
		{"GetJobRoundTrip", getJobRoundTrip},
		{"GetJobNotFound", getJobNotFound},
		{"SetState", setState},
		{"ListJobsStates", listStates},
		{"ListJobsMinScore", listMinScore},
		{"ListJobsText", listText},
		{"ListJobsSource", listSource},
		{"ListJobsSortPosted", listSortPosted},
		{"ListJobsSortScore", listSortScore},
		{"ListJobsLimitOffset", listLimitOffset},
		{"ListJobsLatestScore", listLatestScore},
		{"CachedScore", cachedScore},
		{"ScoresSince", scoresSince},
		{"ScoresSinceIgnoresPrefilter", scoresSinceIgnoresPrefilter},
		{"PrefilterVerdict", prefilterVerdict},
		{"Searches", searches},
		{"SaveSearchUnknownID", saveSearchUnknownID},
		{"DeleteSearchMissing", deleteSearchMissing},
		{"SameKeyTwoJobs", sameKeyTwoJobs},
		{"ProfileNotFound", profileNotFound},
		{"ProfileRoundTrip", profileRoundTrip},
		{"SettingsDefaults", settingsDefaults},
		{"SettingsRoundTrip", settingsRoundTrip},
		{"Runs", runs},
		{"RunsLimit", runsLimit},
		{"SourceRuns", sourceRuns},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, open(t))
		})
	}
}

func mustUpsert(t *testing.T, s domain.Store, jobs ...domain.Job) []domain.Job {
	t.Helper()
	fresh, err := s.UpsertJobs(context.Background(), jobs)
	if err != nil {
		t.Fatalf("UpsertJobs: %v", err)
	}
	return fresh
}

func mustSaveScore(t *testing.T, s domain.Store, sc domain.Score) {
	t.Helper()
	if err := s.SaveScore(context.Background(), sc); err != nil {
		t.Fatalf("SaveScore: %v", err)
	}
}

func newJob(id, company, title string) domain.Job {
	return domain.Job{
		ID:          id,
		Source:      "src",
		ExternalID:  id,
		URL:         "https://example.test/" + id,
		Title:       title,
		Company:     company,
		Location:    "Berlin",
		Remote:      domain.RemoteHybrid,
		Tags:        []string{"a", "b"},
		Description: "description " + id,
		PostedAt:    base,
		FetchedAt:   base,
	}
}

func newScore(jobID string, value int, at time.Time) domain.Score {
	return domain.Score{
		JobID:     jobID,
		Key:       domain.ScoreKey{ContentHash: "c-" + jobID, ProfileHash: "p", Model: "m", PromptVersion: "v1"},
		Value:     value,
		Verdict:   domain.VerdictMaybe,
		Reasons:   []string{"r1", "r2"},
		Matched:   []string{"go"},
		Missing:   []string{"rust"},
		TokensIn:  10,
		TokensOut: 5,
		ScoredAt:  at,
	}
}

func ids(jobs []domain.Job) []string {
	out := make([]string, len(jobs))
	for i, j := range jobs {
		out[i] = j.ID
	}
	return out
}

func viewIDs(views []domain.JobView) []string {
	out := make([]string, len(views))
	for i, v := range views {
		out[i] = v.Job.ID
	}
	return out
}

func expectIDs(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func upsertFreshByID(t *testing.T, s domain.Store) {
	first := mustUpsert(t, s, newJob("a", "Acme", "Dev"), newJob("b", "Beta", "Dev"))
	expectIDs(t, ids(first), []string{"a", "b"})
	second := mustUpsert(t, s, newJob("a", "Acme", "Dev"), newJob("c", "Cora", "Dev"))
	expectIDs(t, ids(second), []string{"c"})
	third := mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	if len(third) != 0 {
		t.Errorf("re-upsert returned %v", ids(third))
	}
}

func upsertFreshByDedupeKey(t *testing.T, s domain.Store) {
	mustUpsert(t, s, newJob("remotive:1", "Acme, Inc.", "Go Developer"))
	other := newJob("jobicy:9", "ACME Inc", "Go  Developer!")
	fresh := mustUpsert(t, s, other)
	if len(fresh) != 0 {
		t.Errorf("same job on a second platform was fresh: %v", ids(fresh))
	}
	if _, err := s.GetJob(context.Background(), "jobicy:9"); err != nil {
		t.Errorf("duplicate by key must still be stored: %v", err)
	}
}

func upsertDuplicatesInBatch(t *testing.T, s domain.Store) {
	fresh := mustUpsert(t, s,
		newJob("a", "Acme", "Dev"),
		newJob("a", "Acme", "Dev"),
		newJob("b", "Acme", "Dev"),
		newJob("c", "Other", "Dev"),
	)
	expectIDs(t, ids(fresh), []string{"a", "c"})
}

func upsertKeepsOrder(t *testing.T, s domain.Store) {
	in := []domain.Job{newJob("z", "Z", "T"), newJob("m", "M", "T"), newJob("a", "A", "T")}
	expectIDs(t, ids(mustUpsert(t, s, in...)), []string{"z", "m", "a"})
}

func upsertKeepsState(t *testing.T, s domain.Store) {
	ctx := context.Background()
	mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	view, err := s.GetJob(ctx, "a")
	if err != nil {
		t.Fatal(err)
	}
	if view.State != domain.StateNew {
		t.Errorf("initial state = %q, want new", view.State)
	}
	if err := s.SetState(ctx, "a", domain.StateSaved); err != nil {
		t.Fatal(err)
	}
	mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	view, _ = s.GetJob(ctx, "a")
	if view.State != domain.StateSaved {
		t.Errorf("state after re-upsert = %q, want saved", view.State)
	}
}

func upsertUpdatesFields(t *testing.T, s domain.Store) {
	mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	changed := newJob("a", "Acme", "Dev")
	changed.Description = "new description"
	mustUpsert(t, s, changed)
	view, err := s.GetJob(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	if view.Job.Description != "new description" {
		t.Errorf("description = %q", view.Job.Description)
	}
}

func getJobRoundTrip(t *testing.T, s domain.Store) {
	j := newJob("a", "Acme", "Dev")
	j.Salary = &domain.Salary{Min: 50000, Max: 70000, Currency: "EUR", Period: "year"}
	j.PostedAt = base.Add(-48 * time.Hour)
	mustUpsert(t, s, j)
	view, err := s.GetJob(context.Background(), "a")
	if err != nil {
		t.Fatal(err)
	}
	got := view.Job
	if got.ID != j.ID || got.Source != j.Source || got.ExternalID != j.ExternalID || got.URL != j.URL ||
		got.Title != j.Title || got.Company != j.Company || got.Location != j.Location ||
		got.Remote != j.Remote || got.Description != j.Description {
		t.Errorf("job = %+v, want %+v", got, j)
	}
	if !slices.Equal(got.Tags, j.Tags) {
		t.Errorf("tags = %v", got.Tags)
	}
	if got.Salary == nil || *got.Salary != *j.Salary {
		t.Errorf("salary = %+v", got.Salary)
	}
	if !got.PostedAt.Equal(j.PostedAt) || !got.FetchedAt.Equal(j.FetchedAt) {
		t.Errorf("times = %v %v", got.PostedAt, got.FetchedAt)
	}
	if view.Score != nil {
		t.Errorf("unscored job has score %+v", view.Score)
	}
}

func getJobNotFound(t *testing.T, s domain.Store) {
	if _, err := s.GetJob(context.Background(), "missing"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func setState(t *testing.T, s domain.Store) {
	ctx := context.Background()
	mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	for _, state := range []domain.JobState{domain.StateSeen, domain.StateApplied, domain.StateHidden, domain.StateFiltered} {
		if err := s.SetState(ctx, "a", state); err != nil {
			t.Fatal(err)
		}
		view, _ := s.GetJob(ctx, "a")
		if view.State != state {
			t.Errorf("state = %q, want %q", view.State, state)
		}
	}
	if err := s.SetState(ctx, "missing", domain.StateSeen); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing job err = %v, want ErrNotFound", err)
	}
}

func seedForListing(t *testing.T, s domain.Store) {
	t.Helper()
	ctx := context.Background()
	a := newJob("a", "Acme", "Go Developer")
	a.PostedAt = base.Add(-1 * time.Hour)
	b := newJob("b", "Beta", "Python Engineer")
	b.PostedAt = base.Add(-2 * time.Hour)
	b.Source = "other"
	b.Description = "Works with KAFKA streams"
	c := newJob("c", "Cora", "Rust Developer")
	c.PostedAt = base.Add(-3 * time.Hour)
	d := newJob("d", "Delta", "Data Analyst")
	d.PostedAt = base.Add(-4 * time.Hour)
	mustUpsert(t, s, a, b, c, d)
	mustSaveScore(t, s, newScore("a", 90, base))
	mustSaveScore(t, s, newScore("b", 50, base))
	mustSaveScore(t, s, newScore("c", 70, base))
	if err := s.SetState(ctx, "b", domain.StateSaved); err != nil {
		t.Fatal(err)
	}
	if err := s.SetState(ctx, "d", domain.StateHidden); err != nil {
		t.Fatal(err)
	}
}

func listStates(t *testing.T, s domain.Store) {
	seedForListing(t, s)
	tests := []struct {
		name   string
		states []domain.JobState
		want   []string
	}{
		{"all", nil, []string{"a", "b", "c", "d"}},
		{"new only", []domain.JobState{domain.StateNew}, []string{"a", "c"}},
		{"saved or hidden", []domain.JobState{domain.StateSaved, domain.StateHidden}, []string{"b", "d"}},
		{"none match", []domain.JobState{domain.StateApplied}, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ListJobs(context.Background(), domain.JobFilter{States: tt.states, Sort: domain.SortPosted})
			if err != nil {
				t.Fatal(err)
			}
			expectIDs(t, viewIDs(got), tt.want)
		})
	}
}

func listMinScore(t *testing.T, s domain.Store) {
	seedForListing(t, s)
	tests := []struct {
		name string
		min  int
		want []string
	}{
		{"zero keeps unscored", 0, []string{"a", "b", "c", "d"}},
		{"one excludes unscored", 1, []string{"a", "b", "c"}},
		{"sixty", 60, []string{"a", "c"}},
		{"exact boundary", 90, []string{"a"}},
		{"above all", 91, []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ListJobs(context.Background(), domain.JobFilter{MinScore: tt.min, Sort: domain.SortPosted})
			if err != nil {
				t.Fatal(err)
			}
			expectIDs(t, viewIDs(got), tt.want)
		})
	}
}

func listText(t *testing.T, s domain.Store) {
	seedForListing(t, s)
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"title", "developer", []string{"a", "c"}},
		{"title mixed case", "GO DEV", []string{"a"}},
		{"company", "cora", []string{"c"}},
		{"description", "kafka", []string{"b"}},
		{"no match", "zzz", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ListJobs(context.Background(), domain.JobFilter{Text: tt.text, Sort: domain.SortPosted})
			if err != nil {
				t.Fatal(err)
			}
			expectIDs(t, viewIDs(got), tt.want)
		})
	}
}

func listSource(t *testing.T, s domain.Store) {
	seedForListing(t, s)
	got, err := s.ListJobs(context.Background(), domain.JobFilter{Source: "other"})
	if err != nil {
		t.Fatal(err)
	}
	expectIDs(t, viewIDs(got), []string{"b"})
}

func listSortPosted(t *testing.T, s domain.Store) {
	seedForListing(t, s)
	got, err := s.ListJobs(context.Background(), domain.JobFilter{Sort: domain.SortPosted})
	if err != nil {
		t.Fatal(err)
	}
	expectIDs(t, viewIDs(got), []string{"a", "b", "c", "d"})
}

func listSortScore(t *testing.T, s domain.Store) {
	seedForListing(t, s)
	got, err := s.ListJobs(context.Background(), domain.JobFilter{Sort: domain.SortScore})
	if err != nil {
		t.Fatal(err)
	}
	expectIDs(t, viewIDs(got), []string{"a", "c", "b", "d"})
}

func listLimitOffset(t *testing.T, s domain.Store) {
	seedForListing(t, s)
	tests := []struct {
		name          string
		limit, offset int
		want          []string
	}{
		{"limit", 2, 0, []string{"a", "b"}},
		{"offset", 0, 1, []string{"b", "c", "d"}},
		{"limit and offset", 2, 1, []string{"b", "c"}},
		{"offset past end", 5, 10, []string{}},
		{"limit larger than set", 50, 0, []string{"a", "b", "c", "d"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ListJobs(context.Background(), domain.JobFilter{Sort: domain.SortPosted, Limit: tt.limit, Offset: tt.offset})
			if err != nil {
				t.Fatal(err)
			}
			expectIDs(t, viewIDs(got), tt.want)
		})
	}
}

func listLatestScore(t *testing.T, s domain.Store) {
	mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	newer := newScore("a", 80, base.Add(2*time.Hour))
	newer.Key.Model = "newer"
	older := newScore("a", 10, base.Add(time.Hour))
	older.Key.Model = "older"
	mustSaveScore(t, s, newer)
	mustSaveScore(t, s, older)
	got, err := s.ListJobs(context.Background(), domain.JobFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Score == nil || got[0].Score.Value != 80 {
		t.Fatalf("list = %+v", got)
	}
	view, _ := s.GetJob(context.Background(), "a")
	if view.Score == nil || view.Score.Value != 80 {
		t.Errorf("GetJob score = %+v", view.Score)
	}
	byMin, _ := s.ListJobs(context.Background(), domain.JobFilter{MinScore: 50})
	if len(byMin) != 1 {
		t.Errorf("MinScore must use the latest score, got %d rows", len(byMin))
	}
}

func cachedScore(t *testing.T, s domain.Store) {
	ctx := context.Background()
	mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	want := newScore("a", 77, base)
	if _, ok, err := s.CachedScore(ctx, want.Key); err != nil || ok {
		t.Fatalf("empty cache: ok=%v err=%v", ok, err)
	}
	mustSaveScore(t, s, want)
	got, ok, err := s.CachedScore(ctx, want.Key)
	if err != nil || !ok {
		t.Fatalf("hit: ok=%v err=%v", ok, err)
	}
	if got.JobID != "a" || got.Value != 77 || got.Verdict != want.Verdict || got.Key != want.Key ||
		got.TokensIn != 10 || got.TokensOut != 5 || !got.ScoredAt.Equal(want.ScoredAt) {
		t.Errorf("score = %+v", got)
	}
	if !slices.Equal(got.Reasons, want.Reasons) || !slices.Equal(got.Matched, want.Matched) || !slices.Equal(got.Missing, want.Missing) {
		t.Errorf("lists = %v %v %v", got.Reasons, got.Matched, got.Missing)
	}
	for name, mutate := range map[string]func(*domain.ScoreKey){
		"content hash":   func(k *domain.ScoreKey) { k.ContentHash = "x" },
		"profile hash":   func(k *domain.ScoreKey) { k.ProfileHash = "x" },
		"model":          func(k *domain.ScoreKey) { k.Model = "x" },
		"prompt version": func(k *domain.ScoreKey) { k.PromptVersion = "x" },
	} {
		k := want.Key
		mutate(&k)
		if _, ok, _ := s.CachedScore(ctx, k); ok {
			t.Errorf("cache hit despite different %s", name)
		}
	}
}

func scoresSince(t *testing.T, s domain.Store) {
	ctx := context.Background()
	mustUpsert(t, s, newJob("a", "Acme", "Dev"), newJob("b", "Beta", "Dev"), newJob("c", "Cora", "Dev"))
	mustSaveScore(t, s, newScore("a", 10, base.Add(-48*time.Hour)))
	mustSaveScore(t, s, newScore("b", 20, base.Add(-time.Hour)))
	mustSaveScore(t, s, newScore("c", 30, base.Add(time.Hour)))
	tests := []struct {
		name  string
		since time.Time
		want  int
	}{
		{"everything", base.Add(-72 * time.Hour), 3},
		{"last day", base.Add(-24 * time.Hour), 2},
		{"future", base.Add(24 * time.Hour), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := s.ScoresSince(ctx, tt.since)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("ScoresSince = %d, want %d", got, tt.want)
			}
		})
	}
}

func scoresSinceIgnoresPrefilter(t *testing.T, s domain.Store) {
	mustUpsert(t, s, newJob("a", "Acme", "Dev"), newJob("b", "Beta", "Dev"))
	billed := newScore("a", 60, base)
	dropped := newScore("b", 0, base)
	dropped.Key.Model = domain.PrefilterModel
	mustSaveScore(t, s, billed)
	mustSaveScore(t, s, dropped)
	got, err := s.ScoresSince(context.Background(), base.Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if got != 1 {
		t.Errorf("ScoresSince = %d, want 1 (prefilter must not count)", got)
	}
}

func prefilterVerdict(t *testing.T, s domain.Store) {
	ctx := context.Background()
	mustUpsert(t, s, newJob("a", "Acme", "Dev"))
	if err := s.SetState(ctx, "a", domain.StateFiltered); err != nil {
		t.Fatal(err)
	}
	mustSaveScore(t, s, domain.Score{
		JobID:    "a",
		Key:      domain.ScoreKey{ContentHash: "c", ProfileHash: "p", Model: domain.PrefilterModel, PromptVersion: "rules1"},
		Value:    0,
		Verdict:  domain.VerdictSkip,
		Reasons:  []string{"avoided company"},
		ScoredAt: base,
	})
	got, err := s.ListJobs(ctx, domain.JobFilter{States: []domain.JobState{domain.StateFiltered}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Score == nil {
		t.Fatalf("filtered list = %+v", got)
	}
	sc := got[0].Score
	if sc.Key.Model != domain.PrefilterModel || sc.Value != 0 || sc.Verdict != domain.VerdictSkip || !slices.Equal(sc.Reasons, []string{"avoided company"}) {
		t.Errorf("score = %+v", sc)
	}
}

func searches(t *testing.T, s domain.Store) {
	ctx := context.Background()
	list, err := s.ListSearches(ctx)
	if err != nil || len(list) != 0 {
		t.Fatalf("initial list = %v err=%v", list, err)
	}
	first, err := s.SaveSearch(ctx, domain.Search{
		Name: "go remote", Keywords: []string{"go", "golang"}, Exclude: []string{"php"},
		Locations: []string{"berlin"}, RemoteOnly: true, MaxAgeDays: 14, Sources: []string{"remotive"}, Enabled: true,
	})
	if err != nil || first == 0 {
		t.Fatalf("SaveSearch id=%d err=%v", first, err)
	}
	second, err := s.SaveSearch(ctx, domain.Search{Name: "rust", Keywords: []string{"rust"}})
	if err != nil || second == 0 || second == first {
		t.Fatalf("second id=%d err=%v", second, err)
	}
	list, _ = s.ListSearches(ctx)
	if len(list) != 2 || list[0].ID != first || list[1].ID != second {
		t.Fatalf("list = %+v", list)
	}
	got := list[0]
	if got.Name != "go remote" || !slices.Equal(got.Keywords, []string{"go", "golang"}) || !slices.Equal(got.Exclude, []string{"php"}) ||
		!slices.Equal(got.Locations, []string{"berlin"}) || !got.RemoteOnly || got.MaxAgeDays != 14 ||
		!slices.Equal(got.Sources, []string{"remotive"}) || !got.Enabled {
		t.Errorf("search = %+v", got)
	}
	if list[1].Enabled {
		t.Error("Enabled false was not preserved")
	}
	updated := list[0]
	updated.Name = "go renamed"
	updated.Enabled = false
	id, err := s.SaveSearch(ctx, updated)
	if err != nil || id != first {
		t.Fatalf("update id=%d err=%v", id, err)
	}
	list, _ = s.ListSearches(ctx)
	if len(list) != 2 || list[0].Name != "go renamed" || list[0].Enabled {
		t.Errorf("after update = %+v", list)
	}
	if err := s.DeleteSearch(ctx, first); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListSearches(ctx)
	if len(list) != 1 || list[0].ID != second {
		t.Errorf("after delete = %+v", list)
	}
}

func profileNotFound(t *testing.T, s domain.Store) {
	if _, err := s.GetProfile(context.Background()); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func profileRoundTrip(t *testing.T, s domain.Store) {
	ctx := context.Background()
	p := domain.Profile{
		Title: "Backend Dev", Summary: "Builds services", Skills: []string{"go", "sql"}, YearsExperience: 6,
		Locations: []string{"berlin"}, RemoteOK: true, MinSalary: &domain.Salary{Min: 60000, Currency: "EUR", Period: "year"},
		MustHave: []string{"go"}, Avoid: []string{"php"}, AvoidCompanies: []string{"Evil Corp"},
	}
	if err := s.SaveProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetProfile(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Hash() != p.Hash() {
		t.Errorf("profile = %+v, want %+v", got, p)
	}
	if got.MinSalary == nil || *got.MinSalary != *p.MinSalary || got.Title != p.Title || got.Summary != p.Summary || !got.RemoteOK || got.YearsExperience != 6 {
		t.Errorf("profile fields = %+v", got)
	}
	p.Title = "Lead"
	p.MinSalary = nil
	if err := s.SaveProfile(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetProfile(ctx)
	if got.Title != "Lead" || got.MinSalary != nil {
		t.Errorf("overwrite = %+v", got)
	}
}

func settingsDefaults(t *testing.T, s domain.Store) {
	got, err := s.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != domain.DefaultSettings() {
		t.Errorf("settings = %+v, want defaults %+v", got, domain.DefaultSettings())
	}
}

func settingsRoundTrip(t *testing.T, s domain.Store) {
	ctx := context.Background()
	want := domain.Settings{Interval: 90 * time.Minute, AlertMinScore: 65, MaxScoresPerRun: 10, MaxScoresPerDay: 40, Model: "other-model"}
	if err := s.SaveSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("settings = %+v, want %+v", got, want)
	}
	want.AlertMinScore = 90
	if err := s.SaveSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetSettings(ctx)
	if got.AlertMinScore != 90 {
		t.Errorf("overwrite = %+v", got)
	}
}

func runs(t *testing.T, s domain.Store) {
	ctx := context.Background()
	list, err := s.ListRuns(ctx, 10)
	if err != nil || len(list) != 0 {
		t.Fatalf("initial = %v err=%v", list, err)
	}
	id, err := s.StartRun(ctx, "schedule")
	if err != nil || id == 0 {
		t.Fatalf("StartRun id=%d err=%v", id, err)
	}
	list, _ = s.ListRuns(ctx, 10)
	if len(list) != 1 || list[0].ID != id || list[0].Trigger != "schedule" || list[0].StartedAt.IsZero() || !list[0].FinishedAt.IsZero() {
		t.Fatalf("started run = %+v", list)
	}
	finished := domain.Run{
		ID: id, FinishedAt: base,
		Fetched: 40, Fresh: 12, Filtered: 5, Scored: 7, Alerted: 2, Errors: []string{"remotive: 503", "jooble: timeout"},
	}
	if err := s.FinishRun(ctx, finished); err != nil {
		t.Fatal(err)
	}
	list, _ = s.ListRuns(ctx, 10)
	got := list[0]
	if got.Fetched != 40 || got.Fresh != 12 || got.Filtered != 5 || got.Scored != 7 || got.Alerted != 2 || !got.FinishedAt.Equal(base) ||
		!slices.Equal(got.Errors, finished.Errors) {
		t.Errorf("finished run = %+v", got)
	}
	if got.Trigger != "schedule" || got.StartedAt.IsZero() || !got.StartedAt.Equal(list[0].StartedAt) {
		t.Errorf("FinishRun lost start data: %+v, started %+v", got, list[0])
	}
}

func runsLimit(t *testing.T, s domain.Store) {
	ctx := context.Background()
	var started []int64
	for _, trigger := range []string{"one", "two", "three"} {
		id, err := s.StartRun(ctx, trigger)
		if err != nil {
			t.Fatal(err)
		}
		started = append(started, id)
	}
	all, _ := s.ListRuns(ctx, 10)
	if len(all) != 3 || all[0].ID != started[2] || all[2].ID != started[0] {
		t.Errorf("order = %+v, want newest first", all)
	}
	limited, _ := s.ListRuns(ctx, 2)
	if len(limited) != 2 || limited[0].Trigger != "three" || limited[1].Trigger != "two" {
		t.Errorf("limited = %+v", limited)
	}
}

func sourceRuns(t *testing.T, s domain.Store) {
	ctx := context.Background()
	got, err := s.LastSourceRun(ctx, "remotive")
	if err != nil || !got.IsZero() {
		t.Fatalf("never run: %v err=%v", got, err)
	}
	if err := s.MarkSourceRun(ctx, "remotive", base); err != nil {
		t.Fatal(err)
	}
	got, _ = s.LastSourceRun(ctx, "remotive")
	if !got.Equal(base) {
		t.Errorf("remotive = %v, want %v", got, base)
	}
	other, _ := s.LastSourceRun(ctx, "jobicy")
	if !other.IsZero() {
		t.Errorf("jobicy = %v, want zero", other)
	}
	later := base.Add(6 * time.Hour)
	if err := s.MarkSourceRun(ctx, "remotive", later); err != nil {
		t.Fatal(err)
	}
	got, _ = s.LastSourceRun(ctx, "remotive")
	if !got.Equal(later) {
		t.Errorf("after overwrite = %v, want %v", got, later)
	}
}

func saveSearchUnknownID(t *testing.T, s domain.Store) {
	id, err := s.SaveSearch(context.Background(), domain.Search{ID: 4242, Name: "ghost"})
	if !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	list, _ := s.ListSearches(context.Background())
	if len(list) != 0 {
		t.Errorf("unknown ID created %d searches (id %d)", len(list), id)
	}
}

func deleteSearchMissing(t *testing.T, s domain.Store) {
	if err := s.DeleteSearch(context.Background(), 4242); err != nil {
		t.Errorf("err = %v, want nil", err)
	}
}

func sameKeyTwoJobs(t *testing.T, s domain.Store) {
	ctx := context.Background()
	mustUpsert(t, s, newJob("a", "Acme", "Dev"), newJob("b", "Beta", "Dev"))
	first := newScore("a", 30, base)
	second := newScore("b", 60, base.Add(time.Hour))
	second.Key = first.Key
	mustSaveScore(t, s, first)
	mustSaveScore(t, s, second)
	for id, want := range map[string]int{"a": 30, "b": 60} {
		view, err := s.GetJob(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if view.Score == nil || view.Score.Value != want {
			t.Errorf("job %s score = %+v, want %d", id, view.Score, want)
		}
	}
	listed, err := s.ListJobs(ctx, domain.JobFilter{MinScore: 1, Sort: domain.SortScore})
	if err != nil {
		t.Fatal(err)
	}
	expectIDs(t, viewIDs(listed), []string{"b", "a"})
	cached, ok, err := s.CachedScore(ctx, first.Key)
	if err != nil || !ok || cached.Value != 60 {
		t.Errorf("cached = %+v ok=%v err=%v, want latest (60)", cached, ok, err)
	}
}
