package jobicy

import (
	"context"
	"errors"
	"net/http"
	"sync"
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

type requestLog struct {
	mu   sync.Mutex
	uris []string
}

func (l *requestLog) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.uris = append(l.uris, r.URL.RequestURI())
		l.mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

func (l *requestLog) list() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.uris...)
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
	a := jobs[0]
	if a.ExternalID != "169112" || a.ID != "jobicy:169112" {
		t.Errorf("id = %q / %q", a.ExternalID, a.ID)
	}
	if a.URL != "https://jobicy.com/jobs/169112-forward-deployed-engineer-20" || a.Title != "Forward Deployed Engineer" {
		t.Errorf("url/title = %q / %q", a.URL, a.Title)
	}
	if a.Location != "USA" || a.Remote != domain.RemoteFull {
		t.Errorf("location/remote = %q / %q", a.Location, a.Remote)
	}
	if want := time.Date(2026, 12, 15, 7, 41, 17, 0, time.UTC); !a.PostedAt.Equal(want) {
		t.Errorf("posted = %v", a.PostedAt)
	}
	if a.Salary == nil || a.Salary.Min != 185000 || a.Salary.Max != 230000 || a.Salary.Currency != "USD" || a.Salary.Period != "year" {
		t.Errorf("salary = %+v", a.Salary)
	}
	has := map[string]bool{}
	for _, tag := range a.Tags {
		has[tag] = true
	}
	for _, want := range []string{"Cybersecurity", "Full-Time"} {
		if !has[want] {
			t.Errorf("tags %v lack %q", a.Tags, want)
		}
	}
	if jobs[1].Salary != nil {
		t.Errorf("salary = %+v, want nil", jobs[1].Salary)
	}
	if jobs[1].Location != "EMEA, LATAM, Canada, USA" {
		t.Errorf("location = %q", jobs[1].Location)
	}
}

func TestStringIndustryAccepted(t *testing.T) {
	body := `{"jobs":[{"id":1,"url":"https://jobicy.com/jobs/1","jobTitle":"T","jobIndustry":"Marketing","jobType":"Contract","jobGeo":"UK"}]}`
	s := newSource(t, sourcetest.JSON([]byte(body)))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("jobs = %v, err = %v", jobs, err)
	}
	if got := jobs[0].Tags; len(got) != 2 || got[0] != "Marketing" || got[1] != "Contract" {
		t.Errorf("tags = %v", got)
	}
}

func TestQueryParameters(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	q := domain.Search{Keywords: []string{"golang", "rust"}, Locations: []string{"Warsaw, Poland", "United States", "Narnia", "Germany"}}
	if _, err := s.Search(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"/api/jobs?count=100&geo=poland&tag=golang",
		"/api/jobs?count=100&geo=usa&tag=golang",
		"/api/jobs?count=100&geo=poland&tag=rust",
		"/api/jobs?count=100&geo=usa&tag=rust",
	}
	got := log.list()
	if len(got) != len(want) {
		t.Fatalf("requests = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestNoKeywordsNoLocations(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	if _, err := s.Search(context.Background(), domain.Search{Locations: []string{"Narnia"}}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 1 || got[0] != "/api/jobs?count=100" {
		t.Errorf("requests = %v", got)
	}
}

func TestCallCap(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	q := domain.Search{Keywords: []string{"a", "b", "c", "d"}, Locations: []string{"usa", "uk", "canada"}}
	if _, err := s.Search(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 6 {
		t.Errorf("requests = %d, want 6", len(got))
	}
}

func TestDuplicatesAcrossCallsRemoved(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"a", "b"}})
	if err != nil || len(jobs) != 3 {
		t.Errorf("jobs = %d, err = %v", len(jobs), err)
	}
}

func TestRefineApplied(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Exclude: []string{"vp"}})
	if err != nil || len(jobs) != 2 {
		t.Errorf("jobs = %d, err = %v", len(jobs), err)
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

func TestInfo(t *testing.T) {
	info := New(sourcetest.Client(t), "").Info()
	if info.Name != Name || info.MinInterval != time.Hour || info.Attribution == "" || info.Homepage == "" {
		t.Errorf("info = %+v", info)
	}
}

func TestMappedGeoSkipsLocalLocationFilter(t *testing.T) {
	body := `{"jobs":[{"id":1,"url":"https://jobicy.com/jobs/1","jobTitle":"T","jobGeo":"EMEA"}]}`
	s := newSource(t, sourcetest.JSON([]byte(body)))
	jobs, err := s.Search(context.Background(), domain.Search{Locations: []string{"Dublin, Ireland"}})
	if err != nil || len(jobs) != 1 {
		t.Errorf("jobs = %v, err = %v", jobs, err)
	}
}

func TestUnmappedLocationFiltersLocally(t *testing.T) {
	body := `{"jobs":[{"id":1,"url":"https://jobicy.com/jobs/1","jobTitle":"T","jobGeo":"USA"}]}`
	s := newSource(t, sourcetest.JSON([]byte(body)))
	jobs, err := s.Search(context.Background(), domain.Search{Locations: []string{"Narnia"}})
	if err != nil || len(jobs) != 0 {
		t.Errorf("jobs = %v, err = %v", jobs, err)
	}
}

func TestIrelandGeo(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	if _, err := s.Search(context.Background(), domain.Search{Locations: []string{"Dublin, Ireland", "IE"}}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 1 || got[0] != "/api/jobs?count=100&geo=ireland" {
		t.Errorf("requests = %v", got)
	}
}
