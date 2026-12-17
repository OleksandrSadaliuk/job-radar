package jooble

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/sourcetest"
)

const testKey = "test-jooble-key-333"

var fixedNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

type call struct {
	method string
	path   string
	body   map[string]string
}

type callLog struct {
	mu    sync.Mutex
	calls []call
}

func (l *callLog) wrap(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		body := map[string]string{}
		_ = json.Unmarshal(raw, &body)
		l.mu.Lock()
		l.calls = append(l.calls, call{r.Method, r.URL.Path, body})
		l.mu.Unlock()
		h.ServeHTTP(w, r)
	})
}

func (l *callLog) list() []call {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]call(nil), l.calls...)
}

func newSource(t *testing.T, h http.Handler) *Source {
	t.Helper()
	s := New(sourcetest.Client(t), sourcetest.Serve(t, h), testKey)
	s.now = func() time.Time { return fixedNow }
	return s
}

func fullPage(t *testing.T, tag string, total int) []byte {
	t.Helper()
	var jobs []map[string]any
	for i := 0; i < pageSize; i++ {
		jobs = append(jobs, map[string]any{
			"id": fmt.Sprintf("%s%d", tag, i), "link": fmt.Sprintf("https://jooble.org/desc/%s%d", tag, i),
			"title": fmt.Sprintf("Engineer %s %d", tag, i), "company": "Co", "location": "Berlin", "snippet": "x", "updated": "2026-12-15T10:00:00",
		})
	}
	out, err := json.Marshal(map[string]any{"totalCount": total, "jobs": jobs})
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
	if a.ExternalID != "-1111111111111111111" || a.ID != "jooble:-1111111111111111111" {
		t.Errorf("id = %q / %q", a.ExternalID, a.ID)
	}
	if a.Title != "Senior Go Developer" || a.Company != "Example GmbH" || a.Location != "Berlin" {
		t.Errorf("job = %+v", a)
	}
	if a.URL != "https://jooble.org/desc/-1111111111111111111" {
		t.Errorf("url = %q", a.URL)
	}
	if want := time.Date(2026, 12, 15, 10, 20, 30, 0, time.UTC); !a.PostedAt.Equal(want) {
		t.Errorf("posted = %v", a.PostedAt)
	}
	if a.Salary != nil {
		t.Errorf("salary = %+v", a.Salary)
	}
	if len(a.Tags) != 1 || a.Tags[0] != "Full-time" {
		t.Errorf("tags = %v", a.Tags)
	}
	if strings.Contains(a.Description, "<b>") || !strings.Contains(a.Description, "Build backend services in Go") {
		t.Errorf("description = %q", a.Description)
	}
	if jobs[1].ExternalID != "2222222222222222222" || jobs[1].Remote != domain.RemoteHybrid || !jobs[1].PostedAt.Equal(time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)) {
		t.Errorf("job 2 = %+v", jobs[1])
	}
	if jobs[2].ExternalID != "3333333333333333333" || jobs[2].Remote != domain.RemoteFull || !jobs[2].PostedAt.Equal(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("job 3 = %+v", jobs[2])
	}
}

func TestRequestShape(t *testing.T) {
	var log callLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	q := domain.Search{Keywords: []string{"golang"}, Locations: []string{"Berlin"}, MaxAgeDays: 7}
	if _, err := s.Search(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != 1 {
		t.Fatalf("calls = %d", len(got))
	}
	c := got[0]
	if c.method != http.MethodPost || c.path != "/api/"+testKey {
		t.Errorf("method/path = %s %s", c.method, c.path)
	}
	want := map[string]string{"keywords": "golang", "location": "Berlin", "page": "1", "ResultOnPage": "50", "datecreatedfrom": "2026-12-10"}
	for k, v := range want {
		if c.body[k] != v {
			t.Errorf("body %s = %q, want %q", k, c.body[k], v)
		}
	}
}

func TestOptionalFieldsOmitted(t *testing.T) {
	var log callLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	c := log.list()[0]
	if _, ok := c.body["datecreatedfrom"]; ok || c.body["keywords"] != "" || c.body["location"] != "" {
		t.Errorf("body = %v", c.body)
	}
}

func TestPagingStopsOnShortPage(t *testing.T) {
	var log callLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 1 {
		t.Errorf("calls = %d", len(got))
	}
}

func TestPagingTwoPages(t *testing.T) {
	var log callLog
	s := newSource(t, log.wrap(sourcetest.Sequence(
		sourcetest.JSON(fullPage(t, "a", 500)), sourcetest.JSON(fullPage(t, "b", 500)), sourcetest.JSON(fullPage(t, "c", 500)),
	)))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != 2 || got[0].body["page"] != "1" || got[1].body["page"] != "2" {
		t.Errorf("calls = %v", got)
	}
	if len(jobs) != 100 {
		t.Errorf("jobs = %d", len(jobs))
	}
}

func TestPagingStopsAtTotalCount(t *testing.T) {
	var log callLog
	s := newSource(t, log.wrap(sourcetest.JSON(fullPage(t, "a", 50))))
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 1 {
		t.Errorf("calls = %d", len(got))
	}
}

func TestCallCap(t *testing.T) {
	var log callLog
	s := newSource(t, log.wrap(sourcetest.JSON(fullPage(t, "a", 9999))))
	q := domain.Search{Keywords: []string{"a", "b", "c"}, Locations: []string{"x", "y", "z"}}
	if _, err := s.Search(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != maxCalls {
		t.Errorf("calls = %d, want %d", len(got), maxCalls)
	}
}

func TestLocationsLimitedToTwo(t *testing.T) {
	var log callLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	if _, err := s.Search(context.Background(), domain.Search{Keywords: []string{"go"}, Locations: []string{"x", "y", "z"}}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != 2 || got[0].body["location"] != "x" || got[1].body["location"] != "y" {
		t.Errorf("calls = %v", got)
	}
}

func TestRefineApplied(t *testing.T) {
	s := newSource(t, sourcetest.JSON(sourcetest.Fixture(t, "page1.json")))
	jobs, err := s.Search(context.Background(), domain.Search{Exclude: []string{"platform"}})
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

func TestKeyNeverInErrors(t *testing.T) {
	s := newSource(t, sourcetest.Status(http.StatusInternalServerError))
	_, err := s.Search(context.Background(), domain.Search{})
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), testKey) {
		t.Errorf("error leaks the key: %v", err)
	}
}

func TestFactoryNeedsKey(t *testing.T) {
	t.Setenv(envKey, "")
	src, err := fromEnv(sourcetest.Client(t))
	if !errors.Is(err, domain.ErrMissingKey) || src != nil || !strings.Contains(err.Error(), envKey) {
		t.Errorf("src = %v, err = %v", src, err)
	}
	t.Setenv(envKey, "k")
	src, err = fromEnv(sourcetest.Client(t))
	if err != nil || src == nil {
		t.Errorf("src = %v, err = %v", src, err)
	}
}

func TestInfo(t *testing.T) {
	info := New(sourcetest.Client(t), "", "k").Info()
	if info.Name != Name || info.MinInterval != time.Hour || info.Attribution == "" || info.Homepage == "" {
		t.Errorf("info = %+v", info)
	}
	if len(info.KeyEnv) != 1 || info.KeyEnv[0] != envKey {
		t.Errorf("key env = %v", info.KeyEnv)
	}
}
