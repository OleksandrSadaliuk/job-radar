package adzuna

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
	Name           = "adzuna"
	defaultBase    = "https://api.adzuna.com"
	defaultCountry = "gb"
	envAppID       = "ADZUNA_APP_ID"
	envAppKey      = "ADZUNA_APP_KEY"
	pageSize       = 50
	maxPages       = 2
	maxLocations   = 2
)

var countryCodes = map[string]string{
	"gb": "gb", "united kingdom": "gb", "uk": "gb", "great britain": "gb",
	"us": "us", "united states": "us", "usa": "us",
	"at": "at", "austria": "at",
	"au": "au", "australia": "au",
	"be": "be", "belgium": "be",
	"br": "br", "brazil": "br",
	"ca": "ca", "canada": "ca",
	"ch": "ch", "switzerland": "ch",
	"de": "de", "germany": "de",
	"es": "es", "spain": "es",
	"fr": "fr", "france": "fr",
	"in": "in", "india": "in",
	"it": "it", "italy": "it",
	"mx": "mx", "mexico": "mx",
	"nl": "nl", "netherlands": "nl",
	"nz": "nz", "new zealand": "nz",
	"pl": "pl", "poland": "pl",
	"sg": "sg", "singapore": "sg",
	"za": "za", "south africa": "za",
}

var currencies = map[string]string{
	"gb": "GBP", "us": "USD", "pl": "PLN", "ca": "CAD", "au": "AUD", "ch": "CHF",
	"in": "INR", "br": "BRL", "mx": "MXN", "nz": "NZD", "sg": "SGD", "za": "ZAR",
	"at": "EUR", "be": "EUR", "de": "EUR", "es": "EUR", "fr": "EUR", "it": "EUR", "nl": "EUR",
}

type Source struct {
	c      *httpx.Client
	base   string
	appID  string
	appKey string
	now    func() time.Time
}

func New(c *httpx.Client, base, appID, appKey string) *Source {
	return &Source{c: c, base: strings.TrimRight(base, "/"), appID: appID, appKey: appKey, now: time.Now}
}

func init() {
	source.Register(Name, fromEnv)
}

func fromEnv(c *httpx.Client) (domain.Source, error) {
	id, okID := config.Secret(envAppID)
	key, okKey := config.Secret(envAppKey)
	if !okID || !okKey {
		return nil, fmt.Errorf("%w: set %s and %s", domain.ErrMissingKey, envAppID, envAppKey)
	}
	return New(c, defaultBase, id, key), nil
}

func (s *Source) Info() domain.SourceInfo {
	return domain.SourceInfo{
		Name:        Name,
		Homepage:    "https://www.adzuna.com",
		KeyEnv:      []string{envAppID, envAppKey},
		MinInterval: 2 * time.Hour,
		Attribution: "Jobs by Adzuna (adzuna.com).",
	}
}

type response struct {
	Results []rawJob `json:"results"`
}

type rawJob struct {
	ID          source.FlexString `json:"id"`
	RedirectURL string            `json:"redirect_url"`
	Title       string            `json:"title"`
	Company     struct {
		DisplayName string `json:"display_name"`
	} `json:"company"`
	Location struct {
		DisplayName string `json:"display_name"`
	} `json:"location"`
	Created     string            `json:"created"`
	Description string            `json:"description"`
	SalaryMin   source.FlexInt    `json:"salary_min"`
	SalaryMax   source.FlexInt    `json:"salary_max"`
	Predicted   source.FlexString `json:"salary_is_predicted"`
	Category    struct {
		Label string `json:"label"`
	} `json:"category"`
	ContractTime string `json:"contract_time"`
	ContractType string `json:"contract_type"`
}

type query struct {
	country string
	where   string
}

func (s *Source) Search(ctx context.Context, q domain.Search) ([]domain.Job, error) {
	now := s.now().UTC()
	var jobs []domain.Job
	for _, qu := range queriesFor(q.Locations) {
		got, err := s.fetchQuery(ctx, q, qu, now)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, got...)
	}
	local := q
	local.Locations = nil
	var out []domain.Job
	for _, j := range source.Unique(jobs) {
		if source.Match(local, j, now) {
			out = append(out, j)
		}
	}
	return out, nil
}

func queriesFor(locations []string) []query {
	var out []query
	seen := map[query]bool{}
	for _, loc := range locations {
		loc = strings.TrimSpace(loc)
		if loc == "" {
			continue
		}
		qu := query{country: defaultCountry, where: loc}
		if code := countryOf(loc); code != "" {
			qu = query{country: code}
		}
		if seen[qu] {
			continue
		}
		seen[qu] = true
		out = append(out, qu)
		if len(out) == maxLocations {
			break
		}
	}
	if len(out) == 0 {
		return []query{{country: defaultCountry}}
	}
	return out
}

func countryOf(loc string) string {
	loc = strings.ToLower(strings.TrimSpace(loc))
	if code, ok := countryCodes[loc]; ok {
		return code
	}
	if i := strings.LastIndex(loc, ","); i >= 0 {
		return countryCodes[strings.TrimSpace(loc[i+1:])]
	}
	return ""
}

func (s *Source) fetchQuery(ctx context.Context, q domain.Search, qu query, now time.Time) ([]domain.Job, error) {
	var jobs []domain.Job
	for n := 1; n <= maxPages; n++ {
		var resp response
		if err := s.c.GetJSON(ctx, s.requestURL(q, qu, n), &resp); err != nil {
			return nil, err
		}
		for _, raw := range resp.Results {
			if j, ok := toJob(raw, qu.country, now); ok {
				jobs = append(jobs, j)
			}
		}
		if len(resp.Results) < pageSize {
			break
		}
	}
	return jobs, nil
}

func (s *Source) requestURL(q domain.Search, qu query, page int) string {
	v := url.Values{}
	v.Set("app_id", s.appID)
	v.Set("app_key", s.appKey)
	v.Set("results_per_page", strconv.Itoa(pageSize))
	v.Set("sort_by", "date")
	v.Set("content-type", "application/json")
	if words := strings.Fields(strings.Join(q.Keywords, " ")); len(words) > 0 {
		v.Set("what_or", strings.Join(words, " "))
	}
	if words := strings.Fields(strings.Join(q.Exclude, " ")); len(words) > 0 {
		v.Set("what_exclude", strings.Join(words, " "))
	}
	if qu.where != "" {
		v.Set("where", qu.where)
	}
	if q.MaxAgeDays > 0 {
		v.Set("max_days_old", strconv.Itoa(q.MaxAgeDays))
	}
	return fmt.Sprintf("%s/v1/api/jobs/%s/search/%d?%s", s.base, url.PathEscape(qu.country), page, v.Encode())
}

func toJob(raw rawJob, country string, now time.Time) (domain.Job, bool) {
	id := strings.TrimSpace(string(raw.ID))
	title := source.Clean(raw.Title)
	if id == "" || raw.RedirectURL == "" || title == "" {
		return domain.Job{}, false
	}
	description := source.Clean(raw.Description)
	return domain.Job{
		ID:          domain.JobID(Name, id),
		Source:      Name,
		ExternalID:  id,
		URL:         raw.RedirectURL,
		Title:       title,
		Company:     strings.TrimSpace(raw.Company.DisplayName),
		Location:    strings.TrimSpace(raw.Location.DisplayName),
		Remote:      source.RemoteFromText(title, description),
		Salary:      salary(raw, country),
		Tags:        source.JoinTags(raw.Category.Label, raw.ContractTime, raw.ContractType),
		Description: description,
		PostedAt:    source.ParseTime(raw.Created, time.RFC3339),
		FetchedAt:   now,
	}, true
}

func salary(raw rawJob, country string) *domain.Salary {
	if string(raw.Predicted) == "1" || (raw.SalaryMin == 0 && raw.SalaryMax == 0) {
		return nil
	}
	return &domain.Salary{
		Min:      int(raw.SalaryMin),
		Max:      int(raw.SalaryMax),
		Currency: currencies[country],
		Period:   "year",
	}
}
