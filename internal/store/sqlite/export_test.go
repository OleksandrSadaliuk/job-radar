package sqlite

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func TestExportImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	src := openTemp(t)
	profile := domain.Profile{
		Title: "Backend Dev", Summary: "Builds services", Skills: []string{"go", "sql"}, YearsExperience: 6,
		Locations: []string{"berlin"}, RemoteOK: true, MinSalary: &domain.Salary{Min: 60000, Currency: "EUR", Period: "year"},
		MustHave: []string{"go"}, Avoid: []string{"php"}, AvoidCompanies: []string{"Evil Corp"},
	}
	settings := domain.Settings{Interval: 90 * time.Minute, AlertMinScore: 70, MaxScoresPerRun: 20, MaxScoresPerDay: 100, Model: "m"}
	searches := []domain.Search{
		{Name: "go remote", Keywords: []string{"go"}, Exclude: []string{"php"}, Locations: []string{"berlin"},
			RemoteOnly: true, MaxAgeDays: 14, Sources: []string{"remotive"}, Enabled: true},
		{Name: "rust", Keywords: []string{"rust"}},
	}
	if err := src.SaveProfile(ctx, profile); err != nil {
		t.Fatal(err)
	}
	if err := src.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	for _, sr := range searches {
		if _, err := src.SaveSearch(ctx, sr); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := src.UpsertJobs(ctx, []domain.Job{{ID: "a", Title: "Dev", Company: "Acme"}}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := src.Export(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "Acme") {
		t.Errorf("export contains jobs:\n%s", buf.String())
	}

	dst := openTemp(t)
	if _, err := dst.SaveSearch(ctx, domain.Search{Name: "stale"}); err != nil {
		t.Fatal(err)
	}
	if err := dst.Import(ctx, &buf); err != nil {
		t.Fatal(err)
	}
	gotProfile, err := dst.GetProfile(ctx)
	if err != nil || gotProfile.Hash() != profile.Hash() || gotProfile.Summary != profile.Summary {
		t.Errorf("profile = %+v err=%v", gotProfile, err)
	}
	if got, _ := dst.GetSettings(ctx); got != settings {
		t.Errorf("settings = %+v, want %+v", got, settings)
	}
	gotSearches, _ := dst.ListSearches(ctx)
	if len(gotSearches) != len(searches) {
		t.Fatalf("searches = %+v", gotSearches)
	}
	for i, want := range searches {
		got := gotSearches[i]
		got.ID = 0
		if got.Name != want.Name || got.RemoteOnly != want.RemoteOnly || got.MaxAgeDays != want.MaxAgeDays ||
			got.Enabled != want.Enabled || !slices.Equal(got.Keywords, want.Keywords) || !slices.Equal(got.Exclude, want.Exclude) ||
			!slices.Equal(got.Locations, want.Locations) || !slices.Equal(got.Sources, want.Sources) {
			t.Errorf("search %d = %+v, want %+v", i, got, want)
		}
	}
	if _, err := dst.GetJob(ctx, "a"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("import created jobs: %v", err)
	}
}

func TestExportWithoutProfile(t *testing.T) {
	var buf bytes.Buffer
	if err := openTemp(t).Export(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), "profile:") {
		t.Errorf("empty store exported a profile:\n%s", buf.String())
	}
}

func TestImportPartialKeepsTheRest(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	if _, err := s.SaveSearch(ctx, domain.Search{Name: "keep"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Import(ctx, strings.NewReader("settings:\n  interval: 2h\n  alert_min_score: 75\n  model: x\n")); err != nil {
		t.Fatal(err)
	}
	list, _ := s.ListSearches(ctx)
	if len(list) != 1 || list[0].Name != "keep" {
		t.Errorf("searches = %+v", list)
	}
	if st, _ := s.GetSettings(ctx); st.Interval != 2*time.Hour || st.AlertMinScore != 75 {
		t.Errorf("settings = %+v", st)
	}
	def := domain.DefaultSettings()
	if st, _ := s.GetSettings(ctx); st.MaxScoresPerRun != def.MaxScoresPerRun || st.MaxScoresPerDay != def.MaxScoresPerDay {
		t.Errorf("omitted fields not defaulted: %+v", st)
	}
	if _, err := s.GetProfile(ctx); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("profile err = %v", err)
	}
}

func TestImportRejectsBadInput(t *testing.T) {
	ctx := context.Background()
	s := openTemp(t)
	if _, err := s.SaveSearch(ctx, domain.Search{Name: "keep"}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]string{
		"unknown field":          "profil:\n  title: x\n",
		"unknown settings field": "settings:\n  intervall: 2h\n",
		"bad interval":           "settings:\n  interval: soon\nsearches: []\n",
		"not yaml mapping":       "- a\n- b\n",
	} {
		if err := s.Import(ctx, strings.NewReader(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if list, _ := s.ListSearches(ctx); len(list) != 1 {
		t.Errorf("failed import changed searches: %+v", list)
	}
}
