package source_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/adzuna"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/arbeitnow"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/himalayas"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/jobicy"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/jooble"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/remotive"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/sourcetest"
)

func TestMissingKeysSkipKeyedSources(t *testing.T) {
	for _, k := range []string{"ADZUNA_APP_ID", "ADZUNA_APP_KEY", "JOOBLE_API_KEY"} {
		t.Setenv(k, "")
	}
	sources, errs := source.All(sourcetest.Client(t))
	var names []string
	for _, s := range sources {
		names = append(names, s.Info().Name)
	}
	want := []string{"arbeitnow", "himalayas", "jobicy", "remotive"}
	if !slices.Equal(names, want) {
		t.Errorf("sources = %v, want %v", names, want)
	}
	if len(errs) != 2 {
		t.Fatalf("errors = %v, want 2", errs)
	}
	for _, err := range errs {
		if !errors.Is(err, domain.ErrMissingKey) {
			t.Errorf("err = %v, want ErrMissingKey", err)
		}
	}
	joined := errs[0].Error() + " " + errs[1].Error()
	for _, want := range []string{"adzuna", "jooble", "ADZUNA_APP_ID", "ADZUNA_APP_KEY", "JOOBLE_API_KEY"} {
		if !strings.Contains(joined, want) {
			t.Errorf("errors lack %q: %s", want, joined)
		}
	}
}

func TestAllSourcesWithKeys(t *testing.T) {
	t.Setenv("ADZUNA_APP_ID", "dummy-id")
	t.Setenv("ADZUNA_APP_KEY", "dummy-key")
	t.Setenv("JOOBLE_API_KEY", "dummy-jooble")
	sources, errs := source.All(sourcetest.Client(t))
	if len(errs) != 0 {
		t.Fatalf("errors = %v", errs)
	}
	registered := source.Names()
	if len(sources) != 6 || len(registered) != 6 {
		t.Fatalf("sources = %d, registered = %v, want 6", len(sources), registered)
	}
	for i, s := range sources {
		info := s.Info()
		if info.Name != registered[i] {
			t.Errorf("info name = %q, registry name = %q", info.Name, registered[i])
		}
		if info.Homepage == "" || info.Attribution == "" {
			t.Errorf("%s: empty homepage or attribution", info.Name)
		}
		if info.MinInterval < time.Hour {
			t.Errorf("%s: min interval %v below 1h", info.Name, info.MinInterval)
		}
	}
}
