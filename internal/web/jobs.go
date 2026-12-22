package web

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const pageSize = 50

var allStates = []domain.JobState{domain.StateNew, domain.StateSeen, domain.StateSaved, domain.StateApplied, domain.StateHidden, domain.StateFiltered}

type listView struct {
	Path     string
	States   []domain.JobState
	Jobs     []domain.JobView
	Sources  []string
	Q        string
	Min      int
	Source   string
	State    string
	Prev     string
	Next     string
	Here     string
	Filtered bool
}

func (s *Server) list(title, path string, states ...domain.JobState) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		v := listView{Path: path, Q: strings.TrimSpace(q.Get("q")), Source: q.Get("source"), Here: r.URL.RequestURI(), Filtered: path == "/filtered"}
		v.Min, _ = strconv.Atoi(q.Get("min"))
		v.Min = min(max(v.Min, 0), 100)
		pageNo, _ := strconv.Atoi(q.Get("page"))
		pageNo = min(max(pageNo, 1), 100_000)
		f := domain.JobFilter{States: states, MinScore: v.Min, Text: v.Q, Source: v.Source, Sort: domain.SortScore, Limit: pageSize + 1, Offset: (pageNo - 1) * pageSize}
		if len(states) > 1 {
			v.States = states
			if st := domain.JobState(q.Get("state")); slices.Contains(states, st) {
				v.State = string(st)
				f.States = []domain.JobState{st}
			}
		}
		jobs, err := s.d.Store.ListJobs(r.Context(), f)
		if err != nil {
			s.fail(w, err)
			return
		}
		if len(jobs) > pageSize {
			jobs = jobs[:pageSize]
			v.Next = pageURL(path, q, pageNo+1)
		}
		if pageNo > 1 {
			v.Prev = pageURL(path, q, pageNo-1)
		}
		v.Jobs = jobs
		for _, src := range s.d.Sources {
			v.Sources = append(v.Sources, src.Name)
		}
		s.render(w, r, http.StatusOK, "list", page{Title: title, Nav: path, Data: v})
	}
}

func pageURL(path string, q url.Values, n int) string {
	c := maps.Clone(q)
	c.Set("page", strconv.Itoa(n))
	return path + "?" + c.Encode()
}

type jobView struct {
	domain.JobView
	Attribution string
	Back        string
}

func (s *Server) job(w http.ResponseWriter, r *http.Request) {
	v, err := s.d.Store.GetJob(r.Context(), r.PathValue("id"))
	if errors.Is(err, domain.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if v.State == domain.StateNew {
		if err := s.d.Store.SetState(r.Context(), v.Job.ID, domain.StateSeen); err != nil {
			s.fail(w, err)
			return
		}
		v.State = domain.StateSeen
	}
	jv := jobView{JobView: v, Attribution: v.Job.Source, Back: r.URL.RequestURI()}
	for _, src := range s.d.Sources {
		if src.Name == v.Job.Source && src.Attribution != "" {
			jv.Attribution = src.Attribution
		}
	}
	s.render(w, r, http.StatusOK, "job", page{Title: v.Job.Title, Nav: "/", Data: jv})
}

func (s *Server) setState(w http.ResponseWriter, r *http.Request) {
	st := domain.JobState(r.FormValue("state"))
	if !slices.Contains(allStates, st) {
		http.Error(w, "bad state", http.StatusBadRequest)
		return
	}
	err := s.d.Store.SetState(r.Context(), r.PathValue("id"), st)
	if errors.Is(err, domain.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	http.Redirect(w, r, back(r, "/"), http.StatusSeeOther)
}
