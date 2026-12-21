package prefilter

import (
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

func TestKeep(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	profile := domain.Profile{
		Locations:      []string{"Dublin", "Ireland"},
		RemoteOK:       true,
		MustHave:       []string{"Go", "Golang"},
		Avoid:          []string{"Senior Manager", "intern"},
		AvoidCompanies: []string{"Evil Corp"},
	}
	search := domain.Search{Exclude: []string{"PHP"}, MaxAgeDays: 7}
	base := domain.Job{
		Title:       "Backend Engineer (Go)",
		Company:     "Good Co",
		Location:    "Dublin, Ireland",
		Remote:      domain.RemoteHybrid,
		Description: "We build services.",
		PostedAt:    now.Add(-48 * time.Hour),
	}
	tests := []struct {
		name   string
		edit   func(j *domain.Job)
		keep   bool
		reason string
	}{
		{"keep", func(*domain.Job) {}, true, ""},
		{"avoid word", func(j *domain.Job) { j.Title = "Go Intern" }, false, "avoid word in title: intern"},
		{"avoid phrase", func(j *domain.Job) { j.Title = "Senior-Manager, Go" }, false, "avoid word in title: Senior Manager"},
		{"avoid word inside other word kept", func(j *domain.Job) { j.Title = "Go Internals Engineer" }, true, ""},
		{"exclude word", func(j *domain.Job) { j.Title = "Go and PHP dev" }, false, "excluded word in title: PHP"},
		{"avoided company", func(j *domain.Job) { j.Company = "evil corp" }, false, "avoided company: evil corp"},
		{"no must have", func(j *domain.Job) { j.Title = "Backend Engineer" }, false, "no must-have skill"},
		{"must have in tags", func(j *domain.Job) { j.Title = "Backend Engineer"; j.Tags = []string{"golang"} }, true, ""},
		{"must have in description", func(j *domain.Job) { j.Title = "Backend Engineer"; j.Description = "Mostly Go." }, true, ""},
		{"wrong location", func(j *domain.Job) { j.Location = "Berlin, Germany" }, false, "location not wanted: Berlin, Germany"},
		{"remote elsewhere kept", func(j *domain.Job) { j.Location = "Berlin"; j.Remote = domain.RemoteFull }, true, ""},
		{"empty location kept", func(j *domain.Job) { j.Location = "" }, true, ""},
		{"too old", func(j *domain.Job) { j.PostedAt = now.Add(-8 * 24 * time.Hour) }, false, "older than max age"},
		{"no posted date kept", func(j *domain.Job) { j.PostedAt = time.Time{} }, true, ""},
	}
	rules := Rules{Clock: fake.NewClock(now)}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			j := base
			tt.edit(&j)
			keep, reason := rules.Keep(profile, search, j)
			if keep != tt.keep || reason != tt.reason {
				t.Fatalf("Keep = %v %q, want %v %q", keep, reason, tt.keep, tt.reason)
			}
		})
	}
}

func TestKeepRemoteNotWanted(t *testing.T) {
	p := domain.Profile{Locations: []string{"Dublin"}}
	j := domain.Job{Title: "Go dev", Location: "Berlin", Remote: domain.RemoteFull}
	if keep, _ := (Rules{}).Keep(p, domain.Search{}, j); keep {
		t.Fatal("remote job kept for a profile without RemoteOK")
	}
}

func TestKeepSymbolWords(t *testing.T) {
	p := domain.Profile{MustHave: []string{"C++"}}
	if keep, _ := (Rules{}).Keep(p, domain.Search{}, domain.Job{Title: "C++ Developer"}); !keep {
		t.Fatal("C++ Developer dropped")
	}
	keep, reason := (Rules{}).Keep(p, domain.Search{}, domain.Job{Title: "Section C lead"})
	if keep || reason != "no must-have skill" {
		t.Fatalf("Keep = %v %q", keep, reason)
	}
}

func TestKeepNilClockUsesNow(t *testing.T) {
	j := domain.Job{Title: "Go dev", PostedAt: time.Now().Add(-30 * 24 * time.Hour)}
	keep, reason := (Rules{}).Keep(domain.Profile{}, domain.Search{MaxAgeDays: 7}, j)
	if keep || reason != "older than max age" {
		t.Fatalf("Keep = %v %q", keep, reason)
	}
}
