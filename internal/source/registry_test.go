package source

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
)

type stubSource struct{ name string }

func (s stubSource) Info() domain.SourceInfo { return domain.SourceInfo{Name: s.name} }

func (s stubSource) Search(context.Context, domain.Search) ([]domain.Job, error) { return nil, nil }

func ok(name string) Factory {
	return func(*httpx.Client) (domain.Source, error) { return stubSource{name}, nil }
}

func TestRegistryOrderAndNames(t *testing.T) {
	r := NewRegistry()
	r.Register("zeta", ok("zeta"))
	r.Register("alpha", ok("alpha"))
	r.Register("mid", ok("mid"))
	if got, want := r.Names(), []string{"alpha", "mid", "zeta"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
	sources, errs := r.All(httpx.New("t"))
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	var got []string
	for _, s := range sources {
		got = append(got, s.Info().Name)
	}
	if want := []string{"alpha", "mid", "zeta"}; !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}

func TestRegistrySkipsMissingKey(t *testing.T) {
	r := NewRegistry()
	r.Register("free", ok("free"))
	r.Register("keyed", func(*httpx.Client) (domain.Source, error) {
		return nil, fmt.Errorf("%w: set KEYED_KEY", domain.ErrMissingKey)
	})
	sources, errs := r.All(httpx.New("t"))
	if len(sources) != 1 || sources[0].Info().Name != "free" {
		t.Errorf("sources = %v", sources)
	}
	if len(errs) != 1 || !errors.Is(errs[0], domain.ErrMissingKey) {
		t.Fatalf("errs = %v", errs)
	}
	if msg := errs[0].Error(); msg != "keyed: missing key: set KEYED_KEY" {
		t.Errorf("msg = %q", msg)
	}
}

func TestRegistryNilSourceReported(t *testing.T) {
	r := NewRegistry()
	r.Register("ghost", func(*httpx.Client) (domain.Source, error) { return nil, nil })
	sources, errs := r.All(httpx.New("t"))
	if len(sources) != 0 || len(errs) != 1 {
		t.Errorf("sources = %v, errs = %v", sources, errs)
	}
}

func TestRegistryPanics(t *testing.T) {
	tests := []struct {
		name string
		do   func(r *Registry)
	}{
		{"duplicate", func(r *Registry) { r.Register("a", ok("a")); r.Register("a", ok("a")) }},
		{"nil factory", func(r *Registry) { r.Register("a", nil) }},
		{"empty name", func(r *Registry) { r.Register("", ok("")) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("want panic")
				}
			}()
			tt.do(NewRegistry())
		})
	}
}
