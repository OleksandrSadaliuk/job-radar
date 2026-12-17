package jooble

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/config"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
)

const (
	Name         = "jooble"
	defaultBase  = "https://jooble.org"
	envKey       = "JOOBLE_API_KEY"
	pageSize     = 50
	maxPages     = 2
	maxCalls     = 8
	maxLocations = 2
)

var updatedLayouts = []string{
	"2006-01-02T15:04:05.0000000",
	"2006-01-02T15:04:05",
	time.RFC3339,
}

type Source struct {
	c    *httpx.Client
	base string
	key  string
	now  func() time.Time
}

func New(c *httpx.Client, base, key string) *Source {
	return &Source{c: c, base: strings.TrimRight(base, "/"), key: key, now: time.Now}
}

func init() {
	source.Register(Name, fromEnv)
}

func fromEnv(c *httpx.Client) (domain.Source, error) {
	key, ok := config.Secret(envKey)
	if !ok {
		return nil, fmt.Errorf("%w: set %s", domain.ErrMissingKey, envKey)
	}
	return New(c, defaultBase, key), nil
}

func (s *Source) Info() domain.SourceInfo {
	return domain.SourceInfo{
		Name:        Name,
		Homepage:    "https://jooble.org",
		KeyEnv:      []string{envKey},
		MinInterval: time.Hour,
		Attribution: "Jobs by Jooble (jooble.org).",
	}
}

type request struct {
	Keywords    string `json:"keywords"`
	Location    string `json:"location"`
	Page        string `json:"page"`
	ResultOnPg  string `json:"ResultOnPage"`
	DateCreated string `json:"datecreatedfrom,omitempty"`
}

type response struct {
	TotalCount source.FlexInt `json:"totalCount"`
	Jobs       []rawJob       `json:"jobs"`
}

type rawJob struct {
	ID       source.FlexString `json:"id"`
	Link     string            `json:"link"`
	Title    string            `json:"title"`
	Company  string            `json:"company"`
	Location string            `json:"location"`
	Snippet  string            `json:"snippet"`
	Updated  string            `json:"updated"`
	Type     string            `json:"type"`
}

func (s *Source) Search(ctx context.Context, q domain.Search) ([]domain.Job, error) {
	now := s.now().UTC()
	locations := q.Locations
	if len(locations) > maxLocations {
		locations = locations[:maxLocations]
	}
	if len(locations) == 0 {
		locations = []string{""}
	}
	calls := 0
	var jobs []domain.Job
	for _, kw := range source.Queries(q.Keywords, source.MaxQueries) {
		for _, loc := range locations {
			got, used, err := s.fetchQuery(ctx, q, kw, loc, maxCalls-calls, now)
			if err != nil {
				return nil, err
			}
			calls += used
			jobs = append(jobs, got...)
		}
	}
	local := q
	local.Locations = nil
	var out []domain.Job
	for _, j := range source.Unique(jobs) {
		if source.Refine(local, j, now) {
			out = append(out, j)
		}
	}
	return out, nil
}

func (s *Source) fetchQuery(ctx context.Context, q domain.Search, kw, loc string, budget int, now time.Time) ([]domain.Job, int, error) {
	var jobs []domain.Job
	calls := 0
	for n := 1; n <= maxPages && calls < budget; n++ {
		body := request{Keywords: kw, Location: loc, Page: strconv.Itoa(n), ResultOnPg: strconv.Itoa(pageSize)}
		if q.MaxAgeDays > 0 {
			body.DateCreated = now.AddDate(0, 0, -q.MaxAgeDays).Format("2006-01-02")
		}
		var resp response
		calls++
		if err := s.c.PostJSON(ctx, s.endpoint(), body, &resp); err != nil {
			return nil, calls, err
		}
		for _, raw := range resp.Jobs {
			if j, ok := toJob(raw, now); ok {
				jobs = append(jobs, j)
			}
		}
		if len(resp.Jobs) < pageSize || n*pageSize >= int(resp.TotalCount) {
			break
		}
	}
	return jobs, calls, nil
}

func (s *Source) endpoint() string {
	return s.base + "/api/" + url.PathEscape(s.key)
}

func toJob(raw rawJob, now time.Time) (domain.Job, bool) {
	id := strings.TrimSpace(string(raw.ID))
	title := source.Clean(raw.Title)
	if id == "" || raw.Link == "" || title == "" {
		return domain.Job{}, false
	}
	return domain.Job{
		ID:          domain.JobID(Name, id),
		Source:      Name,
		ExternalID:  id,
		URL:         raw.Link,
		Title:       title,
		Company:     strings.TrimSpace(raw.Company),
		Location:    strings.TrimSpace(raw.Location),
		Remote:      source.RemoteFromText(title, raw.Location, raw.Type),
		Tags:        source.JoinTags(raw.Type),
		Description: source.Clean(raw.Snippet),
		PostedAt:    source.ParseTime(raw.Updated, updatedLayouts...),
		FetchedAt:   now,
	}, true
}
