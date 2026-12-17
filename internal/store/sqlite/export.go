package sqlite

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type exportDoc struct {
	Profile  *profileDoc  `yaml:"profile,omitempty"`
	Settings *settingsDoc `yaml:"settings,omitempty"`
	Searches *[]searchDoc `yaml:"searches,omitempty"`
}

type salaryDoc struct {
	Min      int    `yaml:"min,omitempty"`
	Max      int    `yaml:"max,omitempty"`
	Currency string `yaml:"currency,omitempty"`
	Period   string `yaml:"period,omitempty"`
}

type profileDoc struct {
	Title           string     `yaml:"title"`
	Summary         string     `yaml:"summary,omitempty"`
	Skills          []string   `yaml:"skills,omitempty"`
	YearsExperience int        `yaml:"years_experience,omitempty"`
	Locations       []string   `yaml:"locations,omitempty"`
	RemoteOK        bool       `yaml:"remote_ok"`
	MinSalary       *salaryDoc `yaml:"min_salary,omitempty"`
	MustHave        []string   `yaml:"must_have,omitempty"`
	Avoid           []string   `yaml:"avoid,omitempty"`
	AvoidCompanies  []string   `yaml:"avoid_companies,omitempty"`
}

type settingsDoc struct {
	Interval        string `yaml:"interval"`
	AlertMinScore   int    `yaml:"alert_min_score"`
	MaxScoresPerRun int    `yaml:"max_scores_per_run"`
	MaxScoresPerDay int    `yaml:"max_scores_per_day"`
	Model           string `yaml:"model"`
}

func (d *settingsDoc) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.MappingNode {
		known := map[string]bool{"interval": true, "alert_min_score": true,
			"max_scores_per_run": true, "max_scores_per_day": true, "model": true}
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i]; !known[k.Value] {
				return fmt.Errorf("line %d: unknown settings field %q", k.Line, k.Value)
			}
		}
	}
	*d = toSettingsDoc(domain.DefaultSettings())
	type plain settingsDoc
	return n.Decode((*plain)(d))
}

type searchDoc struct {
	Name       string   `yaml:"name"`
	Keywords   []string `yaml:"keywords,omitempty"`
	Exclude    []string `yaml:"exclude,omitempty"`
	Locations  []string `yaml:"locations,omitempty"`
	RemoteOnly bool     `yaml:"remote_only"`
	MaxAgeDays int      `yaml:"max_age_days,omitempty"`
	Sources    []string `yaml:"sources,omitempty"`
	Enabled    bool     `yaml:"enabled"`
}

func (s *Store) Export(ctx context.Context, w io.Writer) error {
	var doc exportDoc
	p, err := s.GetProfile(ctx)
	switch {
	case err == nil:
		pd := toProfileDoc(p)
		doc.Profile = &pd
	case !errors.Is(err, domain.ErrNotFound):
		return err
	}
	st, err := s.GetSettings(ctx)
	if err != nil {
		return err
	}
	sd := toSettingsDoc(st)
	doc.Settings = &sd
	searches, err := s.ListSearches(ctx)
	if err != nil {
		return err
	}
	docs := make([]searchDoc, len(searches))
	for i, sr := range searches {
		docs[i] = toSearchDoc(sr)
	}
	doc.Searches = &docs
	enc := yaml.NewEncoder(w)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("encode export: %w", err)
	}
	return enc.Close()
}

func (s *Store) Import(ctx context.Context, r io.Reader) error {
	var doc exportDoc
	dec := yaml.NewDecoder(r)
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode import: %w", err)
	}
	var settings domain.Settings
	if doc.Settings != nil {
		var err error
		if settings, err = fromSettingsDoc(*doc.Settings); err != nil {
			return err
		}
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if doc.Profile != nil {
		if err := writeSingleton(ctx, tx, "profile", fromProfileDoc(*doc.Profile)); err != nil {
			return err
		}
	}
	if doc.Settings != nil {
		if err := writeSingleton(ctx, tx, "settings", settings); err != nil {
			return err
		}
	}
	if doc.Searches != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM searches`); err != nil {
			return err
		}
		for _, sd := range *doc.Searches {
			if _, err := insertSearch(ctx, tx, fromSearchDoc(sd)); err != nil {
				return fmt.Errorf("import search %q: %w", sd.Name, err)
			}
		}
	}
	return tx.Commit()
}

func toSearchDoc(sr domain.Search) searchDoc {
	return searchDoc{Name: sr.Name, Keywords: sr.Keywords, Exclude: sr.Exclude, Locations: sr.Locations,
		RemoteOnly: sr.RemoteOnly, MaxAgeDays: sr.MaxAgeDays, Sources: sr.Sources, Enabled: sr.Enabled}
}

func fromSearchDoc(d searchDoc) domain.Search {
	return domain.Search{Name: d.Name, Keywords: d.Keywords, Exclude: d.Exclude, Locations: d.Locations,
		RemoteOnly: d.RemoteOnly, MaxAgeDays: d.MaxAgeDays, Sources: d.Sources, Enabled: d.Enabled}
}

func toProfileDoc(p domain.Profile) profileDoc {
	d := profileDoc{Title: p.Title, Summary: p.Summary, Skills: p.Skills, YearsExperience: p.YearsExperience,
		Locations: p.Locations, RemoteOK: p.RemoteOK, MustHave: p.MustHave, Avoid: p.Avoid, AvoidCompanies: p.AvoidCompanies}
	if p.MinSalary != nil {
		sal := salaryDoc(*p.MinSalary)
		d.MinSalary = &sal
	}
	return d
}

func fromProfileDoc(d profileDoc) domain.Profile {
	p := domain.Profile{Title: d.Title, Summary: d.Summary, Skills: d.Skills, YearsExperience: d.YearsExperience,
		Locations: d.Locations, RemoteOK: d.RemoteOK, MustHave: d.MustHave, Avoid: d.Avoid, AvoidCompanies: d.AvoidCompanies}
	if d.MinSalary != nil {
		sal := domain.Salary(*d.MinSalary)
		p.MinSalary = &sal
	}
	return p
}

func toSettingsDoc(st domain.Settings) settingsDoc {
	return settingsDoc{Interval: st.Interval.String(), AlertMinScore: st.AlertMinScore,
		MaxScoresPerRun: st.MaxScoresPerRun, MaxScoresPerDay: st.MaxScoresPerDay, Model: st.Model}
}

func fromSettingsDoc(d settingsDoc) (domain.Settings, error) {
	interval, err := time.ParseDuration(d.Interval)
	if err != nil {
		return domain.Settings{}, fmt.Errorf("settings interval %q: %w", d.Interval, err)
	}
	return domain.Settings{Interval: interval, AlertMinScore: d.AlertMinScore, MaxScoresPerRun: d.MaxScoresPerRun,
		MaxScoresPerDay: d.MaxScoresPerDay, Model: d.Model}, nil
}
