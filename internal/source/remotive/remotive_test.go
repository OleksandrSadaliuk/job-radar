package remotive

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/sourcetest"
)

var fixedNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func newSource(t *testing.T, h http.Handler) *Source {
	t.Helper()
	s := New(sourcetest.Client(t), sourcetest.Serve(t, h))
	s.now = func() time.Time { return fixedNow }
	return s
}

func TestMapping(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 3 {
		t.Fatalf("jobs = %d, want 3", len(jobs))
	}
	sourcetest.CheckJobs(t, Name, jobs)
	j := jobs[0]
	if j.ExternalID != "2069746" || j.ID != "remotive:2069746" {
		t.Errorf("id = %q / %q", j.ExternalID, j.ID)
	}
	if j.URL != "https://remotive.com/remote-jobs/software-development/tech-lead-full-stack-rails-engineer-2069746" {
		t.Errorf("url = %q", j.URL)
	}
	if j.Title != "Tech Lead Full-Stack Rails Engineer" || j.Company != "Mitre Media" {
		t.Errorf("title/company = %q / %q", j.Title, j.Company)
	}
	if j.Location != "USA, Canada, USA timezones" || j.Remote != domain.RemoteFull {
		t.Errorf("location/remote = %q / %q", j.Location, j.Remote)
	}
	if want := time.Date(2026, 12, 14, 20, 34, 41, 0, time.UTC); !j.PostedAt.Equal(want) {
		t.Errorf("posted = %v", j.PostedAt)
	}
	if !j.FetchedAt.Equal(fixedNow) {
		t.Errorf("fetched = %v", j.FetchedAt)
	}
	if j.Salary != nil {
		t.Errorf("salary = %+v, want nil", j.Salary)
	}
	has := map[string]bool{}
	for _, tag := range j.Tags {
		has[tag] = true
	}
	for _, want := range []string{"docker", "Software Development", "full_time"} {
		if !has[want] {
			t.Errorf("tags %v lack %q", j.Tags, want)
		}
	}
	if jobs[1].Company != "Coalition Technologies" {
		t.Errorf("company not trimmed: %q", jobs[1].Company)
	}
}

func TestFilterUsesMatch(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"rails"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].ExternalID != "2069746" {
		t.Errorf("jobs = %+v", jobs)
	}
}

func TestOneRequestForManySearches(t *testing.T) {
	var calls atomic.Int32
	body := sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))
	s := newSource(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/remote-jobs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		body.ServeHTTP(w, r)
	}))
	for range 3 {
		if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", calls.Load())
	}
	s.now = func() time.Time { return fixedNow.Add(7 * time.Hour) }
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Errorf("calls = %d, want 2 after interval", calls.Load())
	}
}

func TestEmpty(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "empty.json")))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil || len(jobs) != 0 {
		t.Errorf("jobs = %v, err = %v", jobs, err)
	}
}

func TestMalformed(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "malformed.json")))
	_, err := s.Search(context.Background(), domain.Search{})
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func TestRateLimitedThenSuccess(t *testing.T) {
	s := newSource(t, sourcetest.Flaky(1, sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil || len(jobs) != 3 {
		t.Errorf("jobs = %d, err = %v", len(jobs), err)
	}
}

func TestFailureNotCached(t *testing.T) {
	s := newSource(t, sourcetest.Sequence(sourcetest.Status(404), sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	if _, err := s.Search(context.Background(), domain.Search{}); err == nil {
		t.Fatal("want error")
	}
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil || len(jobs) != 3 {
		t.Errorf("jobs = %d, err = %v", len(jobs), err)
	}
}

func TestInfo(t *testing.T) {
	info := New(sourcetest.Client(t), "").Info()
	if info.Name != Name || info.MinInterval != 6*time.Hour || info.Attribution == "" || info.Homepage == "" {
		t.Errorf("info = %+v", info)
	}
}
