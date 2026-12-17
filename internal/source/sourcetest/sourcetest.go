package sourcetest

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
)

func Client(t testing.TB) *httpx.Client {
	t.Helper()
	return httpx.New("test", httpx.WithSleep(httpx.NoSleep))
}

func Fixture(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return data
}

func Serve(t testing.TB, h http.Handler) string {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return srv.URL
}

func JSON(body []byte) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
}

func Status(code int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
	})
}

func Flaky(first int, then http.Handler) http.Handler {
	var calls atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if int(calls.Add(1)) <= first {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		then.ServeHTTP(w, r)
	})
}

func Sequence(hs ...http.Handler) http.Handler {
	var calls atomic.Int32
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(calls.Add(1)) - 1
		if i >= len(hs) {
			i = len(hs) - 1
		}
		hs[i].ServeHTTP(w, r)
	})
}

func CheckJobs(t testing.TB, name string, jobs []domain.Job) {
	t.Helper()
	for _, j := range jobs {
		if j.ID == "" || j.ExternalID == "" || j.URL == "" || j.Title == "" {
			t.Errorf("job %+v: empty id, external id, url or title", j)
		}
		if j.Source != name {
			t.Errorf("job %s: source = %q, want %q", j.ID, j.Source, name)
		}
		if want := domain.JobID(name, j.ExternalID); j.ID != want {
			t.Errorf("job %s: id = %q, want %q", j.ExternalID, j.ID, want)
		}
		if !j.PostedAt.IsZero() && j.PostedAt.Location() != time.UTC {
			t.Errorf("job %s: PostedAt not UTC: %v", j.ID, j.PostedAt.Location())
		}
		if j.FetchedAt.IsZero() {
			t.Errorf("job %s: FetchedAt is zero", j.ID)
		}
		switch j.Remote {
		case domain.RemoteUnknown, domain.RemoteOnsite, domain.RemoteHybrid, domain.RemoteFull:
		default:
			t.Errorf("job %s: remote = %q", j.ID, j.Remote)
		}
		if utf8.RuneCountInString(j.Description) > 20000 {
			t.Errorf("job %s: description too long", j.ID)
		}
		if strings.Contains(j.Description, "<p>") || strings.Contains(j.Description, "<br") {
			t.Errorf("job %s: description holds html", j.ID)
		}
	}
}
