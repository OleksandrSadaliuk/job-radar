package jobicy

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
	Name        = "jobicy"
	defaultBase = "https://jobicy.com"
	count       = 100
	maxGeos     = 2
)

var geoSlugs = map[string]string{
	"usa": "usa", "us": "usa", "united states": "usa",
	"uk": "uk", "united kingdom": "uk",
	"ie": "ireland", "ireland": "ireland",
	"europe": "europe", "eu": "europe",
	"canada": "canada", "germany": "germany", "poland": "poland", "ukraine": "ukraine",
	"latam": "latam", "apac": "apac", "emea": "emea",
}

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
		Homepage:    "https://jobicy.com",
		MinInterval: time.Hour,
		Attribution: "Jobs from Jobicy (jobicy.com).",
	}
}

type feed struct {
	Jobs []rawJob `json:"jobs"`
}

type rawJob struct {
	ID          source.FlexString `json:"id"`
	URL         string            `json:"url"`
	Title       string            `json:"jobTitle"`
	Company     string            `json:"companyName"`
	Geo         string            `json:"jobGeo"`
	PubDate     string            `json:"pubDate"`
	Industry    source.FlexList   `json:"jobIndustry"`
	Type        source.FlexList   `json:"jobType"`
	Level       string            `json:"jobLevel"`
	SalaryMin   source.FlexInt    `json:"salaryMin"`
	SalaryMax   source.FlexInt    `json:"salaryMax"`
	Currency    string            `json:"salaryCurrency"`
	Period      string            `json:"salaryPeriod"`
	Description string            `json:"jobDescription"`
}

func (s *Source) Search(ctx context.Context, q domain.Search) ([]domain.Job, error) {
	now := s.now().UTC()
	geos := geoSlugsFor(q.Locations)
	var jobs []domain.Job
	for _, query := range source.Queries(q.Keywords, source.MaxQueries) {
		for _, geo := range geos {
			var f feed
			if err := s.c.GetJSON(ctx, s.requestURL(query, geo), &f); err != nil {
				return nil, err
			}
			for _, raw := range f.Jobs {
				if j, ok := toJob(raw, now); ok {
					jobs = append(jobs, j)
				}
			}
		}
	}
	local := q
	if geos[0] != "" {
		local.Locations = nil
	}
	var out []domain.Job
	for _, j := range source.Unique(jobs) {
		if source.Refine(local, j, now) {
			out = append(out, j)
		}
	}
	return out, nil
}

func (s *Source) requestURL(query, geo string) string {
	v := url.Values{}
	v.Set("count", strconv.Itoa(count))
	if query != "" {
		v.Set("tag", query)
	}
	if geo != "" {
		v.Set("geo", geo)
	}
	return s.base + "/api/jobs?" + v.Encode()
}

func geoSlugsFor(locations []string) []string {
	var geos []string
	seen := map[string]bool{}
	for _, loc := range locations {
		slug := lookupGeo(loc)
		if slug == "" || seen[slug] {
			continue
		}
		seen[slug] = true
		geos = append(geos, slug)
		if len(geos) == maxGeos {
			break
		}
	}
	if len(geos) == 0 {
		return []string{""}
	}
	return geos
}

func lookupGeo(loc string) string {
	loc = strings.ToLower(strings.TrimSpace(loc))
	if slug, ok := geoSlugs[loc]; ok {
		return slug
	}
	if i := strings.LastIndex(loc, ","); i >= 0 {
		return geoSlugs[strings.TrimSpace(loc[i+1:])]
	}
	return ""
}

func toJob(raw rawJob, now time.Time) (domain.Job, bool) {
	id := strings.TrimSpace(string(raw.ID))
	title := strings.TrimSpace(raw.Title)
	if id == "" || raw.URL == "" || title == "" {
		return domain.Job{}, false
	}
	tags := append(append([]string{}, raw.Industry...), raw.Type...)
	tags = append(tags, raw.Level)
	return domain.Job{
		ID:          domain.JobID(Name, id),
		Source:      Name,
		ExternalID:  id,
		URL:         raw.URL,
		Title:       title,
		Company:     strings.TrimSpace(raw.Company),
		Location:    strings.Join(strings.Fields(raw.Geo), " "),
		Remote:      domain.RemoteFull,
		Salary:      salary(raw),
		Tags:        source.JoinTags(tags...),
		Description: source.Clean(raw.Description),
		PostedAt:    source.ParseTime(raw.PubDate, time.RFC3339, "2006-01-02 15:04:05"),
		FetchedAt:   now,
	}, true
}

func salary(raw rawJob) *domain.Salary {
	if raw.SalaryMin == 0 && raw.SalaryMax == 0 {
		return nil
	}
	return &domain.Salary{
		Min:      int(raw.SalaryMin),
		Max:      int(raw.SalaryMax),
		Currency: raw.Currency,
		Period:   source.SalaryPeriod(raw.Period),
	}
}
