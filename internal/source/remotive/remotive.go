package remotive

import (
	"context"
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
)

const (
	Name        = "remotive"
	defaultBase = "https://remotive.com"
	minInterval = 6 * time.Hour
	timeLayout  = "2006-01-02T15:04:05"
)

type Source struct {
	c     *httpx.Client
	base  string
	now   func() time.Time
	cache source.FeedCache
}

func New(c *httpx.Client, base string) *Source {
	return &Source{c: c, base: strings.TrimRight(base, "/"), now: time.Now}
}

func init() {
	source.Register(Name, func(c *httpx.Client) (domain.Source, error) {
		return New(c, defaultBase), nil
	})
}

func (s *Source) Info() domain.SourceInfo {
	return domain.SourceInfo{
		Name:        Name,
		Homepage:    "https://remotive.com",
		MinInterval: minInterval,
		Attribution: "Jobs from Remotive (remotive.com). Listings appear 24 hours after posting.",
	}
}

type feed struct {
	Jobs []rawJob `json:"jobs"`
}

type rawJob struct {
	ID          source.FlexString `json:"id"`
	URL         string            `json:"url"`
	Title       string            `json:"title"`
	Company     string            `json:"company_name"`
	Category    string            `json:"category"`
	Tags        []string          `json:"tags"`
	JobType     string            `json:"job_type"`
	PublishedAt string            `json:"publication_date"`
	Location    string            `json:"candidate_required_location"`
	Description string            `json:"description"`
}

func (s *Source) Search(ctx context.Context, q domain.Search) ([]domain.Job, error) {
	now := s.now().UTC()
	all, err := s.cache.Get(now, minInterval, func() ([]domain.Job, error) {
		return s.fetch(ctx, now)
	})
	if err != nil {
		return nil, err
	}
	var out []domain.Job
	for _, j := range all {
		if source.Match(q, j, now) {
			out = append(out, j)
		}
	}
	return out, nil
}

func (s *Source) fetch(ctx context.Context, now time.Time) ([]domain.Job, error) {
	var f feed
	if err := s.c.GetJSON(ctx, s.base+"/api/remote-jobs", &f); err != nil {
		return nil, err
	}
	jobs := make([]domain.Job, 0, len(f.Jobs))
	for _, raw := range f.Jobs {
		if j, ok := toJob(raw, now); ok {
			jobs = append(jobs, j)
		}
	}
	return source.Unique(jobs), nil
}

func toJob(raw rawJob, now time.Time) (domain.Job, bool) {
	id := strings.TrimSpace(string(raw.ID))
	title := strings.TrimSpace(raw.Title)
	if id == "" || raw.URL == "" || title == "" {
		return domain.Job{}, false
	}
	tags := append(append([]string{}, raw.Tags...), raw.Category, raw.JobType)
	return domain.Job{
		ID:          domain.JobID(Name, id),
		Source:      Name,
		ExternalID:  id,
		URL:         raw.URL,
		Title:       title,
		Company:     strings.TrimSpace(raw.Company),
		Location:    strings.TrimSpace(raw.Location),
		Remote:      domain.RemoteFull,
		Tags:        source.JoinTags(tags...),
		Description: source.Clean(raw.Description),
		PostedAt:    source.ParseTime(raw.PublishedAt, timeLayout),
		FetchedAt:   now,
	}, true
}
