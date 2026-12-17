package fake

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Store struct {
	Clock domain.Clock

	mu         sync.Mutex
	jobs       map[string]domain.Job
	states     map[string]domain.JobState
	dedupeKeys map[string]bool
	scores     map[string][]domain.Score
	scoreByKey map[domain.ScoreKey]domain.Score
	searches   map[int64]domain.Search
	nextSearch int64
	profile    *domain.Profile
	settings   *domain.Settings
	runs       []domain.Run
	sourceRuns map[string]time.Time
}

var _ domain.Store = (*Store)(nil)

func NewStore() *Store {
	return &Store{
		jobs:       map[string]domain.Job{},
		states:     map[string]domain.JobState{},
		dedupeKeys: map[string]bool{},
		scores:     map[string][]domain.Score{},
		scoreByKey: map[domain.ScoreKey]domain.Score{},
		searches:   map[int64]domain.Search{},
		sourceRuns: map[string]time.Time{},
	}
}

func (s *Store) now() time.Time {
	if s.Clock != nil {
		return s.Clock.Now()
	}
	return time.Now()
}

func (s *Store) UpsertJobs(_ context.Context, jobs []domain.Job) ([]domain.Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var fresh []domain.Job
	for _, j := range jobs {
		key := domain.DedupeKey(j)
		_, idKnown := s.jobs[j.ID]
		if !idKnown && !s.dedupeKeys[key] {
			fresh = append(fresh, cloneJob(j))
		}
		if !idKnown {
			s.states[j.ID] = domain.StateNew
		}
		s.jobs[j.ID] = cloneJob(j)
		s.dedupeKeys[key] = true
	}
	return fresh, nil
}

func (s *Store) GetJob(_ context.Context, id string) (domain.JobView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[id]; !ok {
		return domain.JobView{}, domain.ErrNotFound
	}
	return s.viewLocked(id), nil
}

func (s *Store) viewLocked(id string) domain.JobView {
	view := domain.JobView{Job: cloneJob(s.jobs[id]), State: s.states[id]}
	if latest, ok := latestScore(s.scores[id]); ok {
		c := cloneScore(latest)
		view.Score = &c
	}
	return view
}

func latestScore(scores []domain.Score) (domain.Score, bool) {
	var best domain.Score
	found := false
	for _, sc := range scores {
		if !found || !sc.ScoredAt.Before(best.ScoredAt) {
			best = sc
			found = true
		}
	}
	return best, found
}

func (s *Store) ListJobs(_ context.Context, f domain.JobFilter) ([]domain.JobView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var views []domain.JobView
	for id := range s.jobs {
		v := s.viewLocked(id)
		if matchesFilter(v, f) {
			views = append(views, v)
		}
	}
	slices.SortFunc(views, func(a, b domain.JobView) int { return compareViews(a, b, f.Sort) })
	if f.Offset > 0 {
		if f.Offset >= len(views) {
			return nil, nil
		}
		views = views[f.Offset:]
	}
	if f.Limit > 0 && f.Limit < len(views) {
		views = views[:f.Limit]
	}
	return views, nil
}

func matchesFilter(v domain.JobView, f domain.JobFilter) bool {
	if len(f.States) > 0 && !slices.Contains(f.States, v.State) {
		return false
	}
	if f.MinScore > 0 && (v.Score == nil || v.Score.Value < f.MinScore) {
		return false
	}
	if f.Source != "" && !strings.EqualFold(f.Source, v.Job.Source) {
		return false
	}
	if f.Text != "" {
		needle := strings.ToLower(f.Text)
		haystack := strings.ToLower(v.Job.Title + "\n" + v.Job.Company + "\n" + v.Job.Description)
		if !strings.Contains(haystack, needle) {
			return false
		}
	}
	return true
}

func compareViews(a, b domain.JobView, by domain.SortBy) int {
	if by == domain.SortScore {
		if c := cmp.Compare(scoreValue(b), scoreValue(a)); c != 0 {
			return c
		}
	}
	if c := b.Job.PostedAt.Compare(a.Job.PostedAt); c != 0 {
		return c
	}
	return cmp.Compare(a.Job.ID, b.Job.ID)
}

func scoreValue(v domain.JobView) int {
	if v.Score == nil {
		return -1
	}
	return v.Score.Value
}

func (s *Store) SetState(_ context.Context, id string, state domain.JobState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.jobs[id]; !ok {
		return domain.ErrNotFound
	}
	s.states[id] = state
	return nil
}

func (s *Store) CachedScore(_ context.Context, k domain.ScoreKey) (domain.Score, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc, ok := s.scoreByKey[k]
	if !ok {
		return domain.Score{}, false, nil
	}
	return cloneScore(sc), true, nil
}

func (s *Store) SaveScore(_ context.Context, sc domain.Score) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sc = cloneScore(sc)
	s.scoreByKey[sc.Key] = sc
	list := s.scores[sc.JobID]
	for i, existing := range list {
		if existing.Key == sc.Key {
			list[i] = sc
			return nil
		}
	}
	s.scores[sc.JobID] = append(list, sc)
	return nil
}

func (s *Store) ScoresSince(_ context.Context, t time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, list := range s.scores {
		for _, sc := range list {
			if sc.Key.Model != domain.PrefilterModel && !sc.ScoredAt.Before(t) {
				n++
			}
		}
	}
	return n, nil
}

func (s *Store) ListSearches(_ context.Context) ([]domain.Search, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Search, 0, len(s.searches))
	for _, sr := range s.searches {
		out = append(out, cloneSearch(sr))
	}
	slices.SortFunc(out, func(a, b domain.Search) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

func (s *Store) SaveSearch(_ context.Context, sr domain.Search) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sr.ID == 0 {
		s.nextSearch++
		sr.ID = s.nextSearch
	} else if _, known := s.searches[sr.ID]; !known {
		return 0, domain.ErrNotFound
	}
	s.searches[sr.ID] = cloneSearch(sr)
	return sr.ID, nil
}

func (s *Store) DeleteSearch(_ context.Context, id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.searches, id)
	return nil
}

func (s *Store) GetProfile(_ context.Context) (domain.Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.profile == nil {
		return domain.Profile{}, domain.ErrNotFound
	}
	return cloneProfile(*s.profile), nil
}

func (s *Store) SaveProfile(_ context.Context, p domain.Profile) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := cloneProfile(p)
	s.profile = &c
	return nil
}

func (s *Store) GetSettings(_ context.Context) (domain.Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.settings == nil {
		return domain.DefaultSettings(), nil
	}
	return *s.settings, nil
}

func (s *Store) SaveSettings(_ context.Context, st domain.Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.settings = &st
	return nil
}

func (s *Store) StartRun(_ context.Context, trigger string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := int64(len(s.runs) + 1)
	s.runs = append(s.runs, domain.Run{ID: id, Trigger: trigger, StartedAt: s.now()})
	return id, nil
}

func (s *Store) FinishRun(_ context.Context, r domain.Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.runs {
		if s.runs[i].ID == r.ID {
			r.StartedAt = s.runs[i].StartedAt
			r.Trigger = s.runs[i].Trigger
			s.runs[i] = cloneRun(r)
			return nil
		}
	}
	return domain.ErrNotFound
}

func (s *Store) ListRuns(_ context.Context, limit int) ([]domain.Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Run, 0, len(s.runs))
	for i := len(s.runs) - 1; i >= 0; i-- {
		out = append(out, cloneRun(s.runs[i]))
	}
	if limit > 0 && limit < len(out) {
		out = out[:limit]
	}
	return out, nil
}

func (s *Store) LastSourceRun(_ context.Context, source string) (time.Time, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sourceRuns[source], nil
}

func (s *Store) MarkSourceRun(_ context.Context, source string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sourceRuns[source] = at
	return nil
}

func (s *Store) Close() error { return nil }

func cloneJob(j domain.Job) domain.Job {
	j.Tags = slices.Clone(j.Tags)
	if j.Salary != nil {
		sal := *j.Salary
		j.Salary = &sal
	}
	return j
}

func cloneScore(sc domain.Score) domain.Score {
	sc.Reasons = slices.Clone(sc.Reasons)
	sc.Matched = slices.Clone(sc.Matched)
	sc.Missing = slices.Clone(sc.Missing)
	return sc
}

func cloneSearch(sr domain.Search) domain.Search {
	sr.Keywords = slices.Clone(sr.Keywords)
	sr.Exclude = slices.Clone(sr.Exclude)
	sr.Locations = slices.Clone(sr.Locations)
	sr.Sources = slices.Clone(sr.Sources)
	return sr
}

func cloneProfile(p domain.Profile) domain.Profile {
	p.Skills = slices.Clone(p.Skills)
	p.Locations = slices.Clone(p.Locations)
	p.MustHave = slices.Clone(p.MustHave)
	p.Avoid = slices.Clone(p.Avoid)
	p.AvoidCompanies = slices.Clone(p.AvoidCompanies)
	if p.MinSalary != nil {
		sal := *p.MinSalary
		p.MinSalary = &sal
	}
	return p
}

func cloneRun(r domain.Run) domain.Run {
	r.Errors = slices.Clone(r.Errors)
	return r
}
