package arbeitnow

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

func twoPages(t *testing.T) http.Handler {
	t.Helper()
	return sourcetest.Sequence(
		sourcetest.JSON(sourcetest.Fixture(t, "page1.json")),
		sourcetest.JSON(sourcetest.Fixture(t, "page2.json")),
	)
}

func TestMapping(t *testing.T) {
	s := newSource(t, twoPages(t))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 5 {
		t.Fatalf("jobs = %d, want 5", len(jobs))
	}
	sourcetest.CheckJobs(t, Name, jobs)
	a := jobs[0]
	if a.ExternalID != "customer-service-representative-serbian-language-bad-oldesloe-382048" {
		t.Errorf("external id = %q", a.ExternalID)
	}
	if a.Title != "Customer Service Representative (Serbian Language)" || a.Company != "Viking EMEA" || a.Location != "Bad Oldesloe" {
		t.Errorf("job = %+v", a)
	}
	if a.Remote != domain.RemoteOnsite {
		t.Errorf("remote = %q, want onsite", a.Remote)
	}
	if want := time.Unix(1797519671, 0).UTC(); !a.PostedAt.Equal(want) {
		t.Errorf("posted = %v", a.PostedAt)
	}
	has := map[string]bool{}
	for _, tag := range a.Tags {
		has[tag] = true
	}
	for _, want := range []string{"Customer Service", "professional / experienced"} {
		if !has[want] {
			t.Errorf("tags %v lack %q", a.Tags, want)
		}
	}
	if jobs[1].Remote != domain.RemoteFull {
		t.Errorf("remote flag job = %q", jobs[1].Remote)
	}
}

func TestRemoteFallbackFromText(t *testing.T) {
	body := `{"data":[{"slug":"a","url":"https://x/a","title":"Dev (Remote)","location":"Berlin","remote":false},{"slug":"b","url":"https://x/b","title":"Dev","location":"Munich hybrid","remote":false}],"links":{"next":null}}`
	s := newSource(t, sourcetest.JSON([]byte(body)))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil || len(jobs) != 2 {
		t.Fatalf("jobs = %v, err = %v", jobs, err)
	}
	if jobs[0].Remote != domain.RemoteFull || jobs[1].Remote != domain.RemoteHybrid {
		t.Errorf("remote = %q, %q", jobs[0].Remote, jobs[1].Remote)
	}
}

func TestPagingFollowsNextAndStops(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(twoPages(t)))
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	got := log.list()
	if len(got) != 2 || got[0] != "/api/job-board-api?page=1" || got[1] != "/api/job-board-api?page=2" {
		t.Errorf("requests = %v", got)
	}
}

func TestPagingCappedAtThree(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "page1.json"))))
	if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
		t.Fatal(err)
	}
	if got := log.list(); len(got) != maxPages {
		t.Errorf("requests = %v, want %d", got, maxPages)
	}
}

func TestOneFetchServesManySearches(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(twoPages(t)))
	for range 3 {
		if _, err := s.Search(context.Background(), domain.Search{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := log.list(); len(got) != 2 {
		t.Errorf("requests = %v, want 2", got)
	}
}

func TestFilterUsesMatch(t *testing.T) {
	s := newSource(t, twoPages(t))
	jobs, err := s.Search(context.Background(), domain.Search{Keywords: []string{"commercial operations"}})
	if err != nil || len(jobs) != 1 || jobs[0].Title != "Commercial Operations Manager (m/w/d)" {
		t.Errorf("jobs = %+v, err = %v", jobs, err)
	}
}

func TestEmpty(t *testing.T) {
	var log requestLog
	s := newSource(t, log.wrap(sourcetest.JSON(sourcetest.Fixture(t, "empty.json"))))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil || len(jobs) != 0 {
		t.Errorf("jobs = %v, err = %v", jobs, err)
	}
	if got := log.list(); len(got) != 1 {
		t.Errorf("requests = %v", got)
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
	s := newSource(t, sourcetest.Flaky(1, twoPages(t)))
	jobs, err := s.Search(context.Background(), domain.Search{})
	if err != nil || len(jobs) != 5 {
		t.Errorf("jobs = %d, err = %v", len(jobs), err)
	}
}

func TestInfo(t *testing.T) {
	info := New(sourcetest.Client(t), "").Info()
	if info.Name != Name || info.MinInterval != time.Hour || info.Attribution == "" || info.Homepage == "" {
		t.Errorf("info = %+v", info)
	}
}
