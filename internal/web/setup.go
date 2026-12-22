package web

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const geminiKeyURL = "https://aistudio.google.com/apikey"

type setupView struct {
	Profile   domain.Profile
	Search    domain.Search
	ScoringOn bool
	KeyURL    string
	Err       string
}

func (s *Server) firstRun(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		empty, err := s.empty(r.Context())
		if err != nil {
			s.fail(w, err)
			return
		}
		if empty {
			http.Redirect(w, r, "/setup", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func (s *Server) empty(ctx context.Context) (bool, error) {
	_, err := s.d.Store.GetProfile(ctx)
	if !errors.Is(err, domain.ErrNotFound) {
		return false, err
	}
	searches, err := s.d.Store.ListSearches(ctx)
	return len(searches) == 0, err
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	p, err := s.d.Store.GetProfile(r.Context())
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		s.fail(w, err)
		return
	}
	s.renderSetup(w, r, http.StatusOK, setupView{Profile: p})
}

func (s *Server) saveSetup(w http.ResponseWriter, r *http.Request) {
	p, err := s.d.Store.GetProfile(r.Context())
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		s.fail(w, err)
		return
	}
	p.Title = strings.TrimSpace(r.FormValue("title"))
	p.Skills = splitLines(r.FormValue("skills"))
	p.Locations = splitLines(r.FormValue("locations"))
	p.RemoteOK = r.FormValue("remote_ok") != ""
	sr := domain.Search{
		Name:       strings.TrimSpace(r.FormValue("name")),
		Keywords:   splitLines(r.FormValue("keywords")),
		Locations:  splitLines(r.FormValue("search_locations")),
		RemoteOnly: r.FormValue("remote_only") != "",
		Enabled:    true,
	}
	var errs []error
	if p.Title == "" {
		errs = append(errs, errors.New("job title is required"))
	}
	if sr.Name == "" {
		errs = append(errs, errors.New("search name is required"))
	}
	if len(sr.Keywords) == 0 {
		errs = append(errs, errors.New("at least one keyword is required"))
	}
	if err := errors.Join(errs...); err != nil {
		s.renderSetup(w, r, http.StatusBadRequest, setupView{Profile: p, Search: sr, Err: err.Error()})
		return
	}
	if err := s.d.Store.SaveProfile(r.Context(), p); err != nil {
		s.fail(w, err)
		return
	}
	if _, err := s.d.Store.SaveSearch(r.Context(), sr); err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) renderSetup(w http.ResponseWriter, r *http.Request, code int, v setupView) {
	v.ScoringOn = !s.d.ScoringOff
	v.KeyURL = geminiKeyURL
	s.render(w, r, code, "setup", page{Title: "Setup", Data: v})
}
