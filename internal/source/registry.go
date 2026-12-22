package source

import (
	"fmt"
	"slices"
	"strings"

	"github.com/OleksandrSadaliuk/job-radar/internal/config"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
)

type Factory func(c *httpx.Client) (domain.Source, error)

type Registry struct {
	factories map[string]Factory
}

func NewRegistry() *Registry {
	return &Registry{factories: make(map[string]Factory)}
}

func (r *Registry) Register(name string, f Factory) {
	if name == "" {
		panic("source: register with empty name")
	}
	if f == nil {
		panic("source: register " + name + " with nil factory")
	}
	if _, dup := r.factories[name]; dup {
		panic("source: duplicate registration of " + name)
	}
	r.factories[name] = f
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.factories))
	for name := range r.factories {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (r *Registry) All(c *httpx.Client) ([]domain.Source, []error) {
	var sources []domain.Source
	var errs []error
	for _, name := range r.Names() {
		f := r.factories[name]
		src, err := f(c)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		case src == nil:
			errs = append(errs, fmt.Errorf("%s: factory returned no source", name))
		case missingKey(src.Info()):
			errs = append(errs, fmt.Errorf("%s: %w: set %s", name, domain.ErrMissingKey, strings.Join(src.Info().KeyEnv, " and ")))
		default:
			sources = append(sources, src)
		}
	}
	return sources, errs
}

func (r *Registry) Infos(c *httpx.Client) []domain.SourceInfo {
	var infos []domain.SourceInfo
	for _, name := range r.Names() {
		if src, err := r.factories[name](c); err == nil && src != nil {
			infos = append(infos, src.Info())
		}
	}
	return infos
}

func missingKey(info domain.SourceInfo) bool {
	return slices.ContainsFunc(info.KeyEnv, func(name string) bool {
		_, ok := config.Secret(name)
		return !ok
	})
}

var defaultRegistry = NewRegistry()

func Register(name string, f Factory) {
	defaultRegistry.Register(name, f)
}

func All(c *httpx.Client) ([]domain.Source, []error) {
	return defaultRegistry.All(c)
}

func Infos(c *httpx.Client) []domain.SourceInfo {
	return defaultRegistry.Infos(c)
}

func Names() []string {
	return defaultRegistry.Names()
}
