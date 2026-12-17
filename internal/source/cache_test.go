package source

import (
	"errors"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func TestFeedCache(t *testing.T) {
	var c FeedCache
	calls := 0
	fetch := func() ([]domain.Job, error) {
		calls++
		return []domain.Job{{ID: "a"}}, nil
	}
	t0 := fixedNow
	for _, at := range []time.Duration{0, time.Hour, 5 * time.Hour} {
		if _, err := c.Get(t0.Add(at), 6*time.Hour, fetch); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
	if _, err := c.Get(t0.Add(6*time.Hour), 6*time.Hour, fetch); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2 after ttl", calls)
	}
}

func TestFeedCacheKeepsOldOnError(t *testing.T) {
	var c FeedCache
	good := func() ([]domain.Job, error) { return []domain.Job{{ID: "a"}}, nil }
	bad := func() ([]domain.Job, error) { return nil, errors.New("boom") }
	if _, err := c.Get(fixedNow, time.Hour, good); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(fixedNow.Add(2*time.Hour), time.Hour, bad); err == nil {
		t.Fatal("want error")
	}
	jobs, err := c.Get(fixedNow.Add(30*time.Minute), time.Hour, bad)
	if err != nil || len(jobs) != 1 {
		t.Errorf("jobs = %v, err = %v", jobs, err)
	}
}

func TestJoinTags(t *testing.T) {
	got := JoinTags(" Go ", "", "go", "Backend", "BACKEND", "sql")
	want := []string{"Go", "Backend", "sql"}
	if len(got) != len(want) {
		t.Fatalf("got %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
