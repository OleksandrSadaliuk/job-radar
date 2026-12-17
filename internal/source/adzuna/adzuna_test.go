package adzuna

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/sourcetest"
)

const (
	testID  = "test-app-id-111"
	testKey = "test-app-key-222"
)

var fixedNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func newSource(t *testing.T, h http.Handler) *Source {
	t.Helper()
	s := New(sourcetest.Client(t), sourcetest.Serve(t, h), testID, testKey)
	s.now = func() time.Time { return fixedNow }
	return s
}

type requestLog struct {
	mu   sync.Mutex
	reqs []*url.URL
}

func (l *requestLog) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l.mu.Lock()
		l.reqs = append(l.reqs, r.URL)
		l.mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

func (l *requestLog) list() []*url.URL {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]*url.URL(nil), l.reqs...)
}

func fullPage(t *testing.T, tag string) []byte {
	t.Helper()
	var p map[string]any
	if err := json.Unmarshal(sourcetest.Fixture(t, "page1.json"), &p); err != nil {
		t.Fatal(err)
	}
	base := p["results"].([]any)
	var results []any
	for i := 0; i < pageSize; i++ {
		j := map[string]any{}
		for k, v := range base[i%len(base)].(map[string]any) {
			j[k] = v
		}
		j["id"] = fmt.Sprintf("%s-%d", tag, i)
		j["redirect_url"] = fmt.Sprintf("https://example.com/%s-%d", tag, i)
		j["title"] = fmt.Sprintf("Engineer %s %d", tag, i)
		results = append(results, j)
	}
	p["results"] = results
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return out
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
	if a.ExternalID != "4123456789" || a.ID != "adzuna:4123456789" {
		t.Errorf("id = %q / %q", a.ExternalID, a.ID)
	}
	if a.Title != "Senior Go Developer" || a.Company != "Example Software Ltd" || a.Location != "London, South East England" {
		t.Errorf("job = %+v", a)
	}
	if a.URL != "https://www.adzuna.co.uk/jobs/land/ad/4123456789?se=example" {
		t.Errorf("url = %q", a.URL)
	}
	if want := time.Date(2026, 12, 10, 9, 15, 0, 0, time.UTC); !a.PostedAt.Equal(want) {
		t.Errorf("posted = %v", a.PostedAt)
	}
	if a.Remote != domain.RemoteFull {
		t.Errorf("remote = %q", a.Remote)
	}
	if a.Salary == nil || a.Salary.Min != 55000 || a.Salary.Max != 65000 || a.Salary.Currency != "GBP" || a.Salary.Period != "year" {
		t.Errorf("salary = %+v", a.Salary)
	}
	has := map[string]bool{}
	for _, tag := range a.Tags {
		has[tag] = true
	}
	for _, want := range []string{"IT Jobs", "full_time", "permanent"} {
		if !has[want] {
			t.Errorf("tags %v lack %q", a.Tags, want)
		}
	}
	if strings.Contains(a.Description, "<strong>") || !strings.Contains(a.Description, "Senior Go engineer") {
		t.Errorf("description = %q", a.Description)
	}
	if jobs[1].ExternalID != "4123456790" {
		t.Errorf("numeric id = %q", jobs[1].ExternalID)
	}
	if jobs[1].Salary != nil {
		t.Errorf("predicted salary kept: %+v", jobs[1].Salary)
	}
	if jobs[2].Salary != nil || !jobs[2].PostedAt.Equal(time.Date(2026, 12, 14, 8, 30, 0, 0, time.UTC)) {
		t.Errorf("job 3 = %+v", jobs[2])
	}
	if jobs[2].Remote != domain.RemoteHybrid {
		t.Errorf("remote = %q, want hybrid", jobs[2].Remote)
	}
	if jobs[1].Remote != domain.RemoteUnknown {
		t.Errorf("remote = %q, want unknown", jobs[1].Remote)
	}
}

func TestQueryParameters(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	q := domain.Search{
		Keywords:   []string{"go developer", "rust"},
		Exclude:    []string{"junior", "intern"},
		Locations:  []string{"Leeds"},
		MaxAgeDays: 14,
	}
	if _, err := s.Search(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != 1 {
		t.Fatalf("requests = %d", len(got))
	}
	u := got[0]
	if u.Path != "/v1/api/jobs/gb/search/1" {
		t.Errorf("path = %q", u.Path)
	}
	want := map[string]string{
		"app_id": testID, "app_key": testKey, "what_or": "go developer rust", "where": "Leeds", "results_per_page": "50", "max_days_old": "14", "sort_by": "date", "content-type": "application/json",
	}
	for k, v := range want {
		if got := u.Query().Get(k); got != v {
			t.Errorf("param %s = %q, want %q", k, got, v)
		}
	}
	if u.Query().Has("what_exclude") {
		t.Error("what_exclude present")
	}
}

func TestOptionalParametersOmitted(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	u := log.list()[0]
	for _, k := range []string{"what_or", "what_exclude", "where", "max_days_old"} {
		if u.Query().Has(k) {
			t.Errorf("param %s present", k)
		}
	}
}

func TestCountryRouting(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	q := domain.Search{Locations: []string{"Berlin, Germany", "Poland", "Germany", "Atlantis"}}
	if _, err := s.Search(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != 2 || got[0].Path != "/v1/api/jobs/de/search/1" || got[1].Path != "/v1/api/jobs/pl/search/1" {
		t.Fatalf("requests = %v", got)
	}
	for _, u := range got {
		if u.Query().Has("where") {
			t.Errorf("where sent for country query: %v", u)
		}
	}
}

func TestPagingAndCallCap(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.Sequence(
		sourcetest.JSON(fullPage(t, "a")), sourcetest.JSON(fullPage(t, "b")), sourcetest.JSON(fullPage(t, "c")),
	)))
	jobs, err := s.Search(context.Background(), domain.Search{Locations: []string{"Leeds"}})
	if err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != maxPages || got[0].Path != "/v1/api/jobs/gb/search/1" || got[1].Path != "/v1/api/jobs/gb/search/2" {
		t.Errorf("requests = %v", got)
	}
	if len(jobs) != 100 {
		t.Errorf("jobs = %d, want 100", len(jobs))
	}
}

func TestMaxFourCalls(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.Sequence(
		sourcetest.JSON(fullPage(t, "a")), sourcetest.JSON(fullPage(t, "b")), sourcetest.JSON(fullPage(t, "c")), sourcetest.JSON(fullPage(t, "d")), sourcetest.JSON(fullPage(t, "e")),
	)))
	if _, err := s.Search(context.Background(), domain.Search{Locations: []string{"Leeds", "Berlin, Germany", "Warsaw, Poland"}}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 4 {
		t.Errorf("requests = %d, want 4", len(got))
	}
}

func TestPagingStopsOnShortPage(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 1 {
		t.Errorf("requests = %d", len(got))
	}
}

func TestMatchApplied(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go"}})
	if err != nil || len(jobs) != 1 || jobs[0].ExternalID != "4123456789" {
		t.Errorf("jobs = %+v, err = %v", jobs, err)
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

func TestKeysNeverInErrors(t *testing.T) {
	s := newSource(t, sourcetest.Status(http.StatusInternalServerError))
	_, err := s.Search(context.Background(), domain.Search{})
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if msg := err.Error(); strings.Contains(msg, testID) || strings.Contains(msg, testKey) {
		t.Errorf("error leaks a key: %v", err)
	}
}

func TestFactoryNeedsBothKeys(t *testing.T) {
	cases := []struct{ id, key string }{{"", ""}, {"x", ""}, {"", "y"}}
	for _, c := range cases {
		t.Setenv(envAppID, c.id)
		t.Setenv(envAppKey, c.key)
		src, err := fromEnv(sourcetest.Client(t))
		if !errors.Is(err, domain.ErrMissingKey) || src != nil {
			t.Errorf("id=%q key=%q: src = %v, err = %v", c.id, c.key, src, err)
		}
		if msg := err.Error(); !strings.Contains(msg, envAppID) || !strings.Contains(msg, envAppKey) {
			t.Errorf("message lacks env names: %q", msg)
		}
	}
	t.Setenv(envAppID, "x")
	t.Setenv(envAppKey, "y")
	src, err := fromEnv(sourcetest.Client(t))
	if err != nil || src == nil {
		t.Errorf("src = %v, err = %v", src, err)
	}
}

func TestInfo(t *testing.T) {
	info := New(sourcetest.Client(t), "", "a", "b").Info()
	if info.Name != Name || info.MinInterval != 2*time.Hour || info.Attribution == "" || info.Homepage == "" {
		t.Errorf("info = %+v", info)
	}
	if len(info.KeyEnv) != 2 || info.KeyEnv[0] != envAppID || info.KeyEnv[1] != envAppKey {
		t.Errorf("key env = %v", info.KeyEnv)
	}
}
