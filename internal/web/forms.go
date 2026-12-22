package web

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type formView[T any] struct {
	Value   T
	Sources []sourceRow
	Saved   bool
	Err     string
}

func saved(r *http.Request, what string) bool { return r.URL.Query().Get("saved") == what }

func splitLines(s string) []string {
	var out []string
	for line := range strings.Lines(s) {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func formInt(r *http.Request, name string, lo, hi int) (int, error) {
	raw := strings.TrimSpace(r.FormValue(name))
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", name, lo, hi)
	}
	return n, nil
}

func (s *Server) sourceNames() []string {
	names := make([]string, 0, len(s.d.Sources))
	for _, src := range s.d.Sources {
		names = append(names, src.Name)
	}
	return names
}

func (s *Server) searches(w http.ResponseWriter, r *http.Request) {
	list, err := s.d.Store.ListSearches(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, http.StatusOK, "searches", page{Title: "Searches", Data: list})
}

func (s *Server) findSearch(r *http.Request) (domain.Search, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return domain.Search{}, domain.ErrNotFound
	}
	list, err := s.d.Store.ListSearches(r.Context())
	if err != nil {
		return domain.Search{}, err
	}
	i := slices.IndexFunc(list, func(sr domain.Search) bool { return sr.ID == id })
	if i < 0 {
		return domain.Search{}, domain.ErrNotFound
	}
	return list[i], nil
}

func (s *Server) searchForm(w http.ResponseWriter, r *http.Request) {
	sr := domain.Search{Enabled: true}
	if r.PathValue("id") != "" {
		var err error
		if sr, err = s.findSearch(r); err != nil {
			s.notFoundOr(w, r, err)
			return
		}
	}
	s.render(w, r, http.StatusOK, "search", page{Title: "Search", Nav: "/searches", Data: formView[domain.Search]{Value: sr, Sources: s.sourceRows()}})
}

func (s *Server) saveSearch(w http.ResponseWriter, r *http.Request) {
	sr, err := s.parseSearch(r)
	if err != nil {
		s.render(w, r, http.StatusBadRequest, "search", page{Title: "Search", Nav: "/searches", Data: formView[domain.Search]{Value: sr, Sources: s.sourceRows(), Err: err.Error()}})
		return
	}
	if _, err := s.d.Store.SaveSearch(r.Context(), sr); err != nil {
		s.notFoundOr(w, r, err)
		return
	}
	http.Redirect(w, r, "/searches", http.StatusSeeOther)
}

func (s *Server) parseSearch(r *http.Request) (domain.Search, error) {
	sr := domain.Search{
		Name:       strings.TrimSpace(r.FormValue("name")),
		Keywords:   splitLines(r.FormValue("keywords")),
		Exclude:    splitLines(r.FormValue("exclude")),
		Locations:  splitLines(r.FormValue("locations")),
		RemoteOnly: r.FormValue("remote_only") != "",
		Enabled:    r.FormValue("enabled") != "",
	}
	var errs []error
	id, err := formInt(r, "id", 0, 1<<31)
	errs = append(errs, err)
	sr.ID = int64(id)
	sr.MaxAgeDays, err = formInt(r, "max_age_days", 0, 365)
	errs = append(errs, err)
	known := s.sourceNames()
	for _, src := range r.Form["sources"] {
		if !slices.Contains(known, src) {
			errs = append(errs, fmt.Errorf("unknown source %q", src))
			continue
		}
		sr.Sources = append(sr.Sources, src)
	}
	if sr.Name == "" {
		errs = append(errs, errors.New("name is required"))
	}
	if len(sr.Keywords) == 0 {
		errs = append(errs, errors.New("at least one keyword is required"))
	}
	return sr, errors.Join(errs...)
}

func (s *Server) toggleSearch(w http.ResponseWriter, r *http.Request) {
	sr, err := s.findSearch(r)
	if err != nil {
		s.notFoundOr(w, r, err)
		return
	}
	sr.Enabled = !sr.Enabled
	if _, err := s.d.Store.SaveSearch(r.Context(), sr); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/searches", http.StatusSeeOther)
}

func (s *Server) deleteSearch(w http.ResponseWriter, r *http.Request) {
	sr, err := s.findSearch(r)
	if err == nil {
		err = s.d.Store.DeleteSearch(r.Context(), sr.ID)
	}
	if err != nil {
		s.notFoundOr(w, r, err)
		return
	}
	http.Redirect(w, r, "/searches", http.StatusSeeOther)
}

func (s *Server) notFoundOr(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	s.fail(w, err)
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	p, err := s.d.Store.GetProfile(r.Context())
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		s.fail(w, err)
		return
	}
	s.render(w, r, http.StatusOK, "profile", page{Title: "Profile", Data: formView[domain.Profile]{Value: p, Saved: saved(r, "1")}})
}

func (s *Server) saveProfile(w http.ResponseWriter, r *http.Request) {
	p, err := parseProfile(r)
	if err != nil {
		s.render(w, r, http.StatusBadRequest, "profile", page{Title: "Profile", Data: formView[domain.Profile]{Value: p, Err: err.Error()}})
		return
	}
	if err := s.d.Store.SaveProfile(r.Context(), p); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/profile?saved=1", http.StatusSeeOther)
}

func parseProfile(r *http.Request) (domain.Profile, error) {
	p := domain.Profile{
		Title:          strings.TrimSpace(r.FormValue("title")),
		Summary:        strings.TrimSpace(r.FormValue("summary")),
		Skills:         splitLines(r.FormValue("skills")),
		Locations:      splitLines(r.FormValue("locations")),
		RemoteOK:       r.FormValue("remote_ok") != "",
		MustHave:       splitLines(r.FormValue("must_have")),
		Avoid:          splitLines(r.FormValue("avoid")),
		AvoidCompanies: splitLines(r.FormValue("avoid_companies")),
	}
	var errs []error
	var err error
	p.YearsExperience, err = formInt(r, "years", 0, 60)
	errs = append(errs, err)
	minSalary, err := formInt(r, "salary_min", 0, 100_000_000)
	errs = append(errs, err)
	if minSalary > 0 {
		p.MinSalary = &domain.Salary{Min: minSalary, Currency: strings.ToUpper(strings.TrimSpace(r.FormValue("salary_currency"))), Period: strings.TrimSpace(r.FormValue("salary_period"))}
	}
	if p.Title == "" {
		errs = append(errs, errors.New("title is required"))
	}
	return p, errors.Join(errs...)
}

type settingsForm struct {
	domain.Settings
	IntervalText string
}

type settingsView struct {
	formView[settingsForm]
	Keys      []keyGroup
	KeysSaved bool
	KeyErr    string
}

func (s *Server) renderSettings(w http.ResponseWriter, r *http.Request, code int, v settingsView) {
	v.Keys = s.keys()
	s.render(w, r, code, "settings", page{Title: "Settings", Nav: "/settings", Data: v})
}

func newSettingsForm(st domain.Settings) settingsForm {
	return settingsForm{Settings: st, IntervalText: intervalText(st.Interval)}
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	st, err := s.d.Store.GetSettings(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.renderSettings(w, r, http.StatusOK, settingsView{formView: formView[settingsForm]{Value: newSettingsForm(st), Saved: saved(r, "1")}, KeysSaved: saved(r, "keys")})
}

func intervalText(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func (s *Server) saveSettings(w http.ResponseWriter, r *http.Request) {
	f, err := parseSettings(r)
	if err != nil {
		s.renderSettings(w, r, http.StatusBadRequest, settingsView{formView: formView[settingsForm]{Value: f, Err: err.Error()}})
		return
	}
	if err := s.d.Store.SaveSettings(r.Context(), f.Settings); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/settings?saved=1", http.StatusSeeOther)
}

func parseSettings(r *http.Request) (settingsForm, error) {
	f := settingsForm{IntervalText: strings.TrimSpace(r.FormValue("interval"))}
	f.Model = strings.TrimSpace(r.FormValue("model"))
	var errs []error
	var err error
	f.Interval, err = time.ParseDuration(f.IntervalText)
	if err != nil || f.Interval < 15*time.Minute || f.Interval > 7*24*time.Hour {
		errs = append(errs, errors.New("interval must be a duration from 15m to 168h, such as 6h"))
	}
	f.AlertMinScore, err = formInt(r, "alert_min_score", 0, 100)
	errs = append(errs, err)
	f.MaxScoresPerRun, err = formInt(r, "max_per_run", 0, 10_000)
	errs = append(errs, err)
	f.MaxScoresPerDay, err = formInt(r, "max_per_day", 0, 100_000)
	errs = append(errs, err)
	if f.Model == "" {
		errs = append(errs, errors.New("model is required"))
	}
	return f, errors.Join(errs...)
}
