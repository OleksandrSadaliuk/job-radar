package himalayas

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func fullPage(t *testing.T, tag string) []byte {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal(sourcetest.Fixture(t, "page1.json"), &p); err != nil {
		t.Fatal(err)
	}
	base := p["jobs"].([]any)
	var jobs []any
	for i := 0; i < pageSize; i++ {
		j := map[string]any{}
		for k, v := range base[i%len(base)].(map[string]any) {
			j[k] = v
		}
		j["guid"] = fmt.Sprintf("https://himalayas.app/companies/x/jobs/%s-%d", tag, i)
		jobs = append(jobs, j)
	}
	p["jobs"] = jobs
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestMapping(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"golang"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 3 {
		t.Fatalf("jobs = %d, want 3", len(jobs))
	}
	sourcetest.CheckJobs(t, Name, jobs)
	a := jobs[0]
	if a.ExternalID != "https://himalayas.app/companies/supersourcing/jobs/golang-dev" || a.URL != a.ExternalID {
		t.Errorf("id/url = %q / %q", a.ExternalID, a.URL)
	}
	if a.Title != "Golang Dev" || a.Company != "Supersourcing" || a.Location != "India" || a.Remote != domain.RemoteFull {
		t.Errorf("job = %+v", a)
	}
	if want := time.Unix(1796931162, 0).UTC(); !a.PostedAt.Equal(want) {
		t.Errorf("posted = %v, want %v", a.PostedAt, want)
	}
	if a.Salary != nil {
		t.Errorf("salary = %+v, want nil", a.Salary)
	}
	has := map[string]bool{}
	for _, tag := range a.Tags {
		has[tag] = true
	}
	for _, want := range []string{"Golang-Developer", "Mid-level", "Full Time"} {
		if !has[want] {
			t.Errorf("tags %v lack %q", a.Tags, want)
		}
	}
	if jobs[1].Location != "Worldwide" {
		t.Errorf("empty restrictions location = %q", jobs[1].Location)
	}
	sal := jobs[2].Salary
	if sal == nil || sal.Min != 70000 || sal.Max != 110000 || sal.Currency != "EUR" || sal.Period != "year" {
		t.Errorf("salary = %+v", sal)
	}
}

func TestQueryParameters(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	if _, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go lang"}}); err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != 1 || got[0] != "/jobs/api/search?page=1&q=go+lang" {
		t.Errorf("requests = %v", got)
	}
}

func TestEmptyQueryUsesBrowseFeed(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(fullPage(t, "a"))))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != 1 || got[0] != "/jobs/api?limit=20" {
		t.Errorf("requests = %v", got)
	}
	if len(jobs) != 20 {
		t.Errorf("jobs = %d", len(jobs))
	}
}

func TestPagingStopsAtMaxPages(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.Sequence(
		sourcetest.JSON(fullPage(t, "a")),
		sourcetest.JSON(fullPage(t, "b")),
		sourcetest.JSON(fullPage(t, "c")),
	)))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != maxPages {
		t.Errorf("requests = %v, want %d", got, maxPages)
	}
	if len(jobs) != 40 {
		t.Errorf("jobs = %d, want 40", len(jobs))
	}
}

func TestPagingStopsOnShortPage(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	if _, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go"}}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 1 {
		t.Errorf("requests = %v", got)
	}
}

func TestQueriesCapped(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	kw := []string{"a", "b", "c", "d", "e"}
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: kw})
	if err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 3 {
		t.Errorf("requests = %v, want 3", got)
	}
	if len(jobs) != 3 {
		t.Errorf("duplicates not removed: %d jobs", len(jobs))
	}
}

func TestRefineApplied(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"golang"}, Exclude: []string{"senior"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 2 {
		t.Errorf("jobs = %d, want 2", len(jobs))
	}
}

func TestEmpty(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "empty.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go"}})
	if err != nil || len(jobs) != 0 {
		t.Errorf("jobs = %v, err = %v", jobs, err)
	}
}

func TestMalformed(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "malformed.json")))
	_, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go"}})
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func TestRateLimitedThenSuccess(t *testing.T) {
	s := newSource(t, sourcetest.Flaky(1, sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go"}})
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
