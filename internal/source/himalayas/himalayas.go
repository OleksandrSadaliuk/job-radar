package himalayas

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
	Name        = "himalayas"
	defaultBase = "https://himalayas.app"
	pageSize    = 20
	maxPages    = 2
)

type Source struct {
	c    *httpx.Client
	base string
	now  func() time.Time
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
		Homepage:    "https://himalayas.app",
		MinInterval: time.Hour,
		Attribution: "Jobs from Himalayas (himalayas.app).",
	}
}

type page struct {
	Jobs []rawJob `json:"jobs"`
}

type rawJob struct {
	GUID            string         `json:"guid"`
	ApplicationLink string         `json:"applicationLink"`
	Title           string         `json:"title"`
	Company         string         `json:"companyName"`
	Locations       []string       `json:"locationRestrictions"`
	PubDate         int64          `json:"pubDate"`
	Categories      []string       `json:"categories"`
	Seniority       []string       `json:"seniority"`
	EmploymentType  string         `json:"employmentType"`
	MinSalary       source.FlexInt `json:"minSalary"`
	MaxSalary       source.FlexInt `json:"maxSalary"`
	Currency        string         `json:"currency"`
	SalaryPeriod    string         `json:"salaryPeriod"`
	Description     string         `json:"description"`
	Excerpt         string         `json:"excerpt"`
}

func (s *Source) Search(ctx context.Context, q domain.Search) ([]domain.Job, error) {
	now := s.now().UTC()
	var jobs []domain.Job
	for _, query := range source.Queries(q.Keywords, source.MaxQueries) {
		got, err := s.fetchQuery(ctx, query, now)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, got...)
	}
	var out []domain.Job
	for _, j := range source.Unique(jobs) {
		if source.Refine(q, j, now) {
			out = append(out, j)
		}
	}
	return out, nil
}

func (s *Source) fetchQuery(ctx context.Context, query string, now time.Time) ([]domain.Job, error) {
	var jobs []domain.Job
	pages := maxPages
	if query == "" {
		pages = 1
	}
	for n := 1; n <= pages; n++ {
		var p page
		if err := s.c.GetJSON(ctx, s.pageURL(query, n), &p); err != nil {
			return nil, err
		}
		for _, raw := range p.Jobs {
			if j, ok := toJob(raw, now); ok {
				jobs = append(jobs, j)
			}
		}
		if len(p.Jobs) < pageSize {
			break
		}
	}
	return jobs, nil
}

func (s *Source) pageURL(query string, n int) string {
	v := url.Values{}
	if query == "" {
		v.Set("limit", strconv.Itoa(pageSize))
		return s.base + "/jobs/api?" + v.Encode()
	}
	v.Set("q", query)
	v.Set("page", strconv.Itoa(n))
	return s.base + "/jobs/api/search?" + v.Encode()
}

func toJob(raw rawJob, now time.Time) (domain.Job, bool) {
	id := strings.TrimSpace(raw.GUID)
	link := id
	if link == "" {
		link = strings.TrimSpace(raw.ApplicationLink)
		id = link
	}
	title := strings.TrimSpace(raw.Title)
	if id == "" || link == "" || title == "" {
		return domain.Job{}, false
	}
	location := strings.Join(raw.Locations, ", ")
	if location == "" {
		location = "Worldwide"
	}
	description := raw.Description
	if strings.TrimSpace(description) == "" {
		description = raw.Excerpt
	}
	tags := append(append([]string{}, raw.Categories...), raw.Seniority...)
	tags = append(tags, raw.EmploymentType)
	var posted time.Time
	if raw.PubDate > 0 {
		posted = time.Unix(raw.PubDate, 0).UTC()
	}
	return domain.Job{
		ID:          domain.JobID(Name, id),
		Source:      Name,
		ExternalID:  id,
		URL:         link,
		Title:       title,
		Company:     strings.TrimSpace(raw.Company),
		Location:    location,
		Remote:      domain.RemoteFull,
		Salary:      salary(raw),
		Tags:        source.JoinTags(tags...),
		Description: source.Clean(description),
		PostedAt:    posted,
		FetchedAt:   now,
	}, true
}

func salary(raw rawJob) *domain.Salary {
	if raw.MinSalary == 0 && raw.MaxSalary == 0 {
		return nil
	}
	return &domain.Salary{
		Min:      int(raw.MinSalary),
		Max:      int(raw.MaxSalary),
		Currency: raw.Currency,
		Period:   period(raw.SalaryPeriod),
	}
}

func period(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "hourly":
		return "hour"
	case "daily":
		return "day"
	case "weekly":
		return "week"
	case "monthly":
		return "month"
	default:
		return "year"
	}
}
