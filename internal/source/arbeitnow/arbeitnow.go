package arbeitnow

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
)

const (
	Name        = "arbeitnow"
	defaultBase = "https://www.arbeitnow.com"
	maxPages    = 3
	minInterval = time.Hour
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
		Homepage:    "https://www.arbeitnow.com",
		MinInterval: minInterval,
		Attribution: "Jobs from Arbeitnow (arbeitnow.com).",
	}
}

type page struct {
	Data  []rawJob `json:"data"`
	Links struct {
		Next *string `json:"next"`
	} `json:"links"`
}

type rawJob struct {
	Slug        string   `json:"slug"`
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Company     string   `json:"company_name"`
	Location    string   `json:"location"`
	Remote      bool     `json:"remote"`
	CreatedAt   int64    `json:"created_at"`
	Tags        []string `json:"tags"`
	JobTypes    []string `json:"job_types"`
	Description string   `json:"description"`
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
	var jobs []domain.Job
	for n := 1; n <= maxPages; n++ {
		var p page
		endpoint := s.base + "/api/job-board-api?" + url.Values{"page": {strconv.Itoa(n)}}.Encode()
		if err := s.c.GetJSON(ctx, endpoint, &p); err != nil {
			return nil, err
		}
		for _, raw := range p.Data {
			if j, ok := toJob(raw, now); ok {
				jobs = append(jobs, j)
			}
		}
		if len(p.Data) == 0 || p.Links.Next == nil || *p.Links.Next == "" {
			break
		}
	}
	return source.Unique(jobs), nil
}

func toJob(raw rawJob, now time.Time) (domain.Job, bool) {
	id := strings.TrimSpace(raw.Slug)
	title := strings.TrimSpace(raw.Title)
	if id == "" || raw.URL == "" || title == "" {
		return domain.Job{}, false
	}
	var posted time.Time
	if raw.CreatedAt > 0 {
		posted = time.Unix(raw.CreatedAt, 0).UTC()
	}
	tags := append(append([]string{}, raw.Tags...), raw.JobTypes...)
	return domain.Job{
		ID:          domain.JobID(Name, id),
		Source:      Name,
		ExternalID:  id,
		URL:         raw.URL,
		Title:       title,
		Company:     strings.TrimSpace(raw.Company),
		Location:    strings.TrimSpace(raw.Location),
		Remote:      remoteMode(raw),
		Tags:        source.JoinTags(tags...),
		Description: source.Clean(raw.Description),
		PostedAt:    posted,
		FetchedAt:   now,
	}, true
}

func remoteMode(raw rawJob) domain.RemoteMode {
	if raw.Remote {
		return domain.RemoteFull
	}
	if mode := source.RemoteFromText(raw.Location, raw.Title); mode != domain.RemoteUnknown {
		return mode
	}
	return domain.RemoteOnsite
}
