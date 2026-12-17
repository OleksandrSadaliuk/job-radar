# P2 Sources: implementation design

Companion to P2-sources.md. That file holds the tasks and the log; this one holds the how. Where they disagree, ask the planner.

## Ground rules

- Branch `phase/P2-sources` (exists). Commit per task `P2: <task>`. Never push, never merge.
- Owned paths: `internal/source/**` only. Plus the Log, Status and Contract requests sections of P2-sources.md and the P2 line in PLAN.md.
- No comments in code. No new modules in go.mod. Stdlib only.
- Before each commit: `gofmt -w ./internal/source`, `go vet ./...`, `golangci-lint run ./...`, `go test ./...`. All green.
- No network in tests. Network is allowed only to record fixtures by hand with `curl`.
- No `-race` (no gcc on this box).
- Secrets come only from `config.Secret`. Never print, log, commit or put a key in a fixture, URL in an error, or test name.

## Package map

```
internal/source/
  registry.go         Registry, Factory, Register, All
  match.go            Match, Refine
  clean.go            Clean
  text.go             RemoteFromText, ParseTime, Queries, Unique
  jsonx.go            FlexInt, FlexString
  sources_test.go     package source_test, imports all adapters, key acceptance
  README.md           T11
  httpx/              Client
  sourcetest/         test helpers shared by adapter tests
  remotive/ himalayas/ jobicy/ themuse/ arbeitnow/ adzuna/ jooble/
    <name>.go  <name>_test.go  testdata/*.json
```

Import direction: adapters import `source`, `source/httpx`, `domain`, `config`. `source` imports `httpx` and `domain`. `sourcetest` imports `httpx`, `domain` and `testing`. No cycles.

## T1 httpx

```go
package httpx

type Option func(*Client)

type Client struct {
	http      *http.Client
	userAgent string
	tries     int
	baseDelay time.Duration
	maxDelay  time.Duration
	maxBody   int64
	sleep     func(ctx context.Context, d time.Duration) error
}

func New(version string, opts ...Option) *Client
func WithSleep(f func(ctx context.Context, d time.Duration) error) Option
func NoSleep(ctx context.Context, d time.Duration) error

func (c *Client) GetJSON(ctx context.Context, rawURL string, out any) error
func (c *Client) PostJSON(ctx context.Context, rawURL string, body, out any) error

type StatusError struct {
	Host string
	Code int
}
func (e *StatusError) Error() string
func (e *StatusError) Unwrap() error
```

Defaults: `http.Client{Timeout: 20 * time.Second}`, tries 3, baseDelay 1 s, maxDelay 30 s, maxBody 10 MiB, sleep is a timer select on `ctx.Done()`. `NoSleep` returns `ctx.Err()` and is for tests.

User-Agent: `JobRadar/<version> (+https://github.com/OleksandrSadaliuk/job-radar)`. Also send `Accept: application/json`. PostJSON marshals body and sets `Content-Type: application/json`; the body bytes are rebuilt with `bytes.NewReader` on each try.

Retry loop, per try:
1. Build request with ctx. `Do`.
2. Transport error: if `ctx.Err() != nil` return `ctx.Err()` unwrapped. Else retryable.
3. Status 429 or 5xx: retryable. Read `Retry-After` (integer seconds or HTTP date). If it is larger than maxDelay, stop now and fail. Else wait that, or `baseDelay << attempt` capped at maxDelay when the header is absent.
4. Other non-2xx: fail at once with `*StatusError`.
5. 2xx: decode `io.LimitReader(body, maxBody)` with `json.NewDecoder` into out. A decode error is `fmt.Errorf("decode %s: %w: %v", host, domain.ErrSourceUnavailable, err)`.
Always drain (bounded) and close the body. The last try does not sleep.

Error rules:
- Every failure except ctx errors satisfies `errors.Is(err, domain.ErrSourceUnavailable)`. `StatusError.Unwrap` returns `domain.ErrSourceUnavailable`.
- Errors name the host only. Never `req.URL.String()`. `http.Client.Do` returns `*url.Error` carrying the full URL with keys: unwrap it with `errors.As` and keep only `ue.Err`. Message shape: `GET api.adzuna.com: <cause>: source unavailable`.

Tests (`httpx_test.go`, `httptest.Server`, `WithSleep` recording delays):
- GET decodes JSON, sends the User-Agent and Accept.
- POST sends body and Content-Type, decodes reply.
- 429 with `Retry-After: 2` then 200: two calls, recorded delay 2 s.
- 503 three times: three calls, `errors.Is(err, domain.ErrSourceUnavailable)`, `errors.As` gives `*StatusError{Code: 503}`.
- 404: one call, no sleep.
- `Retry-After: 3600`: one call, fails, no sleep.
- Backoff without header: delays 1 s then 2 s.
- Malformed JSON: error wraps ErrSourceUnavailable.
- Secret redaction: request to `/api/SECRET123?app_key=SECRET456` against a closed server and against a 500 server; error string contains neither.
- Cancelled ctx during sleep returns `context.Canceled`.

## T2 match, clean, text, jsonx

### Normalisation

`normalize(s)`: lower case, then split on any rune that is not a letter, digit, `+` or `#`, join with single spaces, pad with a space on both ends. `phrase(k)` is `normalize(k)` too. A keyword hits when `strings.Contains(normalize(text), phrase(k))`. So `go` does not hit `good`, `c++` hits `C++`, `node.js` hits `Node.js`, `.net` hits `ASP.NET`. Empty keyword list means every job hits.

### Match and Refine

```go
func Match(s domain.Search, j domain.Job, now time.Time) bool
func Refine(s domain.Search, j domain.Job, now time.Time) bool
```

`Refine` is everything except the keyword rule. Adapters with server-side keyword search use `Refine`; feed adapters use `Match`.

- Keyword: any of `s.Keywords` hits title, tags joined, or description.
- Exclude: no `s.Exclude` entry hits the title.
- Remote only: if `s.RemoteOnly`, require `j.Remote == domain.RemoteFull`.
- Location: if `s.Locations` is empty, pass. Else pass if any location hits `j.Location` (same normalisation), or the job is `RemoteFull` and its location is empty or hits one of `worldwide`, `anywhere`, `global`.
- Age: if `s.MaxAgeDays > 0` and `PostedAt` is not zero, require `!PostedAt.Before(now.AddDate(0, 0, -s.MaxAgeDays))`. A zero PostedAt passes.

### Clean

`func Clean(s string) string`, stdlib only, a small scanner:
- If the input has no `<` but has `&lt;`, run `html.UnescapeString` first (some feeds double-escape).
- Drop `<script>` and `<style>` with their content. Drop comments `<!-- -->`.
- Tags `br p div li ul ol tr h1..h6 section article blockquote` become a newline; `li` start also adds `- `. Every other tag is removed.
- `html.UnescapeString` on the remaining text; ` ` becomes a space.
- Per line: collapse spaces and tabs to one space, trim. Collapse three or more newlines to two. Trim the whole.
- Cap at 20 000 runes (cut on a rune boundary).

### text.go

```go
func RemoteFromText(parts ...string) domain.RemoteMode
func ParseTime(s string, layouts ...string) time.Time
func Queries(keywords []string, max int) []string
func Unique(jobs []domain.Job) []domain.Job
const MaxQueries = 3
```

- `RemoteFromText`: normalised join of parts; `hybrid` gives Hybrid; else `remote`, `anywhere`, `worldwide`, `work from home` give Full; else Unknown.
- `ParseTime`: tries each layout; layouts without a zone are parsed with `time.ParseInLocation(..., time.UTC)`; result `.UTC()`; zero time when none fits or s is empty.
- `Queries`: trimmed non-empty keywords, first `max`; when none, `[]string{""}` so a search with no keywords still makes one call.
- `Unique`: keep first job per `ID`, order kept.

### jsonx.go

```go
type FlexInt int
type FlexString string
```

`FlexInt.UnmarshalJSON` accepts a number (truncate floats), a numeric string, `""` or `null` (zero). `FlexString` accepts a string, a number (verbatim digits via `json.Number`, so 19-digit ids survive) or null.

Tests: table tests for every rule above, including `go` vs `good`, `c++`, exclude on title only, remote-only, location with worldwide remote, age boundary, zero PostedAt, Clean on nested lists, script, entities, double escape, 20 000 rune cap with multibyte text, ParseTime with and without zone, FlexInt from `"85000"`, `85000.5`, `null`, FlexString from `1234567890123456789`.

## T3 registry and sourcetest

```go
package source

type Factory func(c *httpx.Client) (domain.Source, error)

type Registry struct {
	mu        sync.Mutex
	factories map[string]Factory
}

func NewRegistry() *Registry
func (r *Registry) Register(name string, f Factory)
func (r *Registry) All(c *httpx.Client) ([]domain.Source, []error)
func (r *Registry) Names() []string

func Register(name string, f Factory)
func All(c *httpx.Client) ([]domain.Source, []error)
func Names() []string
```

- Package functions delegate to an unexported default registry.
- Register panics on empty name, nil factory or a duplicate name.
- All walks names sorted. A factory error becomes `fmt.Errorf("%s: %w", name, err)` in the error slice, the source is skipped. A nil source with nil error is also skipped with an error. Sources come back in name order.
- Each adapter: `func init() { source.Register(Name, factory) }`. P7 will blank-import the adapters in `cmd/jobradar` (a main package, so revive allows it). Not this phase.

Tests on `NewRegistry()`: order, missing key skipped and reported with `errors.Is(err, domain.ErrMissingKey)`, duplicate panics, nil factory panics.

### sourcetest

```go
package sourcetest

func Client(t testing.TB) *httpx.Client
func Fixture(t testing.TB, name string) []byte
func Serve(t testing.TB, h http.Handler) string
func JSON(body []byte) http.Handler
func Status(code int) http.Handler
func Flaky(first int, then http.Handler) http.Handler
func Sequence(hs ...http.Handler) http.Handler
func CheckJobs(t testing.TB, name string, jobs []domain.Job)
```

- `Client` is `httpx.New("test", httpx.WithSleep(httpx.NoSleep))`.
- `Fixture` reads `testdata/<name>` relative to the calling test's package dir.
- `Serve` starts `httptest.NewServer`, registers Close with `t.Cleanup`, returns its URL.
- `Flaky` answers 429 with `Retry-After: 0` for the first call, then delegates. Use `sync/atomic`.
- `Sequence` serves handler i on call i, the last one after that.
- `CheckJobs` asserts the acceptance invariants for every job: non-empty ID, Source == name, URL, Title, ExternalID; `ID == domain.JobID(name, ExternalID)`; PostedAt zero or `Location() == time.UTC`; FetchedAt not zero; Remote is one of the four modes; Description at most 20 000 runes and has no `<p>` or `<br`.

## Adapter template

Every adapter follows this shape. Names are fixed so the seven look alike.

```go
package remotive

const (
	Name        = "remotive"
	defaultBase = "https://remotive.com"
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

func (s *Source) Info() domain.SourceInfo
func (s *Source) Search(ctx context.Context, q domain.Search) ([]domain.Job, error)
```

Keyed adapters take keys in `New(c, base, key...)`; the factory reads them with `config.Secret` and, if any is missing, returns `nil, fmt.Errorf("%w: set %s", domain.ErrMissingKey, "ADZUNA_APP_ID and ADZUNA_APP_KEY")`. Only env names in messages, never values.

Common rules:
- Build URLs with `net/url` (`url.Values`, `url.PathEscape`). Never string-concat user input.
- Each raw item maps through `toJob(raw, now) (domain.Job, bool)`. Drop an item (false) when id, URL or title is empty.
- `ID = domain.JobID(Name, ExternalID)`, `Source = Name`, `FetchedAt = now().UTC()`, `Description = source.Clean(...)`, `PostedAt` via `source.ParseTime` or `time.Unix(...).UTC()`.
- Tags: platform tags plus category, type and level labels, trimmed, empty dropped, no duplicates.
- Salary: only from numeric fields, never parsed from free text; nil when both ends are zero.
- After collecting: `source.Unique`, then `source.Match` (feed adapters) or `source.Refine` (search adapters).
- Any request error aborts the whole Search with `nil, err`. No partial results.
- Hard call caps per Search are constants in the adapter. Stop paging early when a page is empty, shorter than the page size, or the platform says it is the last.
- Tests set `s.now` to a fixed time (package-internal tests), serve fixtures with `sourcetest`, and cover: mapping of one job field by field, `CheckJobs` on all, paging stop (count requests with an atomic counter), empty result, malformed JSON is `ErrSourceUnavailable`, 429 then success via `Flaky`, and the query parameters the adapter sends (assert in the handler). Keyed adapters also test the factory with `t.Setenv(<KEY>, "")` giving `ErrMissingKey`.

### Fixtures

- Record with `curl -s -A "JobRadar/dev (+https://github.com/OleksandrSadaliuk/job-radar)"` into the adapter's `testdata/`. For keyed sources, only when the key is in the environment; read it in the shell, never echo it.
- Trim to 3 jobs, shorten long descriptions, keep the HTML shape. Remove names, emails and phone numbers of people. Keep company names.
- Files: `page1.json`, `page2.json` (only where paging is tested), `empty.json` (the real empty shape), `malformed.json` (a truncated copy of page1).
- If a key is missing, build the fixture from the official docs example and say so in the log line: `fixture from docs, live [VERIFY] pending`.
- If the live endpoint or payload differs from this design, follow the live API, update this design's section for that adapter in the same commit, and say `[VERIFY] changed` in the log line.

## Adapters

All endpoints, params and fields below are [VERIFY]. Check each against the docs and a live call before coding.

### T4 remotive (feed, cached)

- `GET {base}/api/remote-jobs`, no params. Response `{"jobs":[...]}`.
- Remotive asks for at most 4 calls a day, and Search is called once per saved search. So cache the decoded feed in the Source behind a `sync.Mutex` with its fetch time; reuse it while `now - fetchedAt < MinInterval`. Exactly one HTTP call per 6 h however many searches run. Test that two Search calls make one request.
- Fields: `id` int to ExternalID; `url`; `title`; `company_name`; `tags`; `category` and `job_type` into tags; `candidate_required_location` to Location; Remote always Full; `publication_date` layout `2006-01-02T15:04:05` in UTC; `description` HTML; `salary` is free text, ignore.
- Filter: Match.
- Info: Homepage `https://remotive.com`, MinInterval 6 h, Attribution `Jobs from Remotive (remotive.com). Listings appear 24 hours after posting.`

### T5 himalayas (search)

- `GET {base}/jobs/api/search?q=<query>&page=<n>`, n from 1; with an empty query use `GET {base}/jobs/api?limit=20`, one page (offset is deprecated upstream).
- 20 results a call without a key. Per Search: `source.Queries(q.Keywords, source.MaxQueries)`, up to 2 pages each, stop on fewer than 20.
- Fields: `guid` (job page URL) to ExternalID and URL, `applicationLink` as URL fallback; `title`; `companyName`; `locationRestrictions` joined `, ` to Location, empty means `Worldwide`; Remote Full; `pubDate` unix seconds; `categories`, `seniority`, `employmentType` into tags; `minSalary`, `maxSalary` FlexInt with `currency` and Period from `salaryPeriod` (annual year, monthly month, hourly hour, default year); `description` HTML, fallback `excerpt`.
- Filter: Refine.
- Info: Homepage `https://himalayas.app`, MinInterval 1 h, Attribution `Jobs from Himalayas (himalayas.app).`

### T6 jobicy (search)

- `GET {base}/api/jobs?count=100&tag=<query>` (the unified endpoint; `/api/v2/remote-jobs` is legacy) plus `geo=<slug>` when one of `q.Locations` maps to a slug. Small table, lowercase keys: usa, us, united states to `usa`; uk, united kingdom to `uk`; ie and ireland to `ireland` (live geo=ireland returns Ireland jobs); europe and eu to `europe`; canada; germany; poland; ukraine; latam; apac; emea. Unknown locations: omit geo and let Refine decide. One geo per call; at most 2 geos. Calls per Search at most `MaxQueries * 2`. No paging.
- Fields: `id` to ExternalID; `url`; `jobTitle`; `companyName`; `jobGeo` to Location; Remote Full; `pubDate` RFC 3339; `jobIndustry`, `jobType`, `jobLevel` into tags (industry and type may be a string or a list: decoded with `source.FlexList`); `salaryMin`, `salaryMax` FlexInt, `salaryCurrency`, Period from `salaryPeriod` via `source.SalaryPeriod`; `jobDescription` HTML.
- Filter: Refine.
- Info: Homepage `https://jobicy.com`, MinInterval 1 h, Attribution `Jobs from Jobicy (jobicy.com).`

### T7 themuse (feed filtered by location)

BLOCKED 2026-12-17: `GET https://www.themuse.com/api/public/jobs` answers 404 (Next.js not-found page) with any User-Agent; `/developers/api/v2` is now an About page. Not built. DROPPED by the user, review after P7 (PLAN.md D12). Acceptance in sources_test.go counts 6 sources, not 7.

- `GET {base}/api/public/jobs?page=<n>&descending=true` plus repeated `location=` params: `Flexible / Remote` when `q.RemoteOnly` or when Locations is empty, and each entry of `q.Locations` as given. Pages 0 to 4 at most; stop when `page+1 >= page_count` or results are empty.
- Fields: `id` to ExternalID; `refs.landing_page` URL; `name` title; `company.name`; `locations[].name` joined `; `; Remote via `RemoteFromText(location names)`, with `Flexible / Remote` giving Full; `publication_date` RFC 3339; `categories[].name`, `levels[].name`, `tags[].name` into tags; `contents` HTML.
- Filter: Match.
- Info: Homepage `https://www.themuse.com`, MinInterval 1 h, Attribution `Jobs from The Muse (themuse.com).`

### T8 arbeitnow (feed, cached)

- `GET {base}/api/job-board-api?page=<n>`, n from 1, at most 3 pages; stop when `links.next` is null or `data` is empty. Same feed cache as remotive, TTL MinInterval, one fetch serves every Search in that window.
- Fields: `slug` to ExternalID; `url`; `title`; `company_name`; `location`; `remote` true gives Full, else `RemoteFromText(location, title)` and Unknown falls back to Onsite; `created_at` unix seconds; `tags` and `job_types` into tags; `description` HTML.
- Filter: Match.
- Info: Homepage `https://www.arbeitnow.com`, MinInterval 1 h, Attribution `Jobs from Arbeitnow (arbeitnow.com).`

### T9 adzuna (keyed search)

- Keys `ADZUNA_APP_ID`, `ADZUNA_APP_KEY`. `New(c, base, appID, appKey string)`. defaultBase `https://api.adzuna.com`.
- `GET {base}/v1/api/jobs/{country}/search/{page}` with `app_id`, `app_key`, `what_or` (all keyword words joined by spaces, so one query covers every keyword; phrases are enforced afterwards by Match), `what_exclude` (Exclude joined by spaces), `where`, `results_per_page=50`, `max_days_old` when MaxAgeDays > 0, `sort_by=date`, `content-type=application/json`.
- Country: a table of Adzuna countries (gb, us, at, au, be, br, ca, ch, de, es, fr, in, it, mx, nl, nz, pl, sg, za) keyed by code and English name. For each location in `q.Locations` (at most 2): if the whole string or its last comma part names a country, query that country with no `where`; else query `defaultCountry` with `where=<location>`. No locations: one query on `defaultCountry`. `defaultCountry = "gb"` as a constant; `ie` is not in the Adzuna country list I could check (the API answers 401 before validating the country, so a no-key request cannot tell), so gb stays. Pages 1 and 2, stop on fewer than 50. At most 4 calls per Search; with MinInterval 2 h that stays under 250 a day for a few searches.
- Fields: `id` FlexString to ExternalID; `redirect_url`; `title` (may hold `<strong>`, run Clean); `company.display_name`; `location.display_name`; `created` RFC 3339; `description` (snippet, Clean); `salary_min`, `salary_max` FlexInt with currency from the country table (gb GBP, us USD, pl PLN, ca CAD, au AUD, ch CHF, in INR, br BRL, mx MXN, nz NZD, sg SGD, za ZAR, euro countries EUR), Period `year`; drop salary when `salary_is_predicted` is `"1"`; `category.label`, `contract_time`, `contract_type` into tags; Remote via `RemoteFromText(title, description)`, Unknown stays Unknown.
- Filter: Match.
- Info: KeyEnv both names, Homepage `https://www.adzuna.com`, MinInterval 2 h, Attribution `Jobs by Adzuna (adzuna.com).`
- Test the redaction end to end: a 500 from the fixture server, error string has neither key value.

### T10 jooble (keyed search, POST)

- Key `JOOBLE_API_KEY`. `New(c, base, key string)`. defaultBase `https://jooble.org`. URL `{base}/api/{url.PathEscape(key)}`.
- Body `{"keywords": <query>, "location": <loc>, "page": "<n>", "ResultOnPage": "50"}` and `"datecreatedfrom": "YYYY-MM-DD"` when MaxAgeDays > 0 (param names [VERIFY]). Queries from `source.Queries` times locations (at most 2, or one empty), pages 1 and 2, stop on fewer than 50 or when collected reaches `totalCount`. At most 12 calls per Search; cap with a constant `maxCalls = 8` and stop there.
- Fields: `id` FlexString (big integers) to ExternalID; `link` URL; `title`; `company`; `location`; `snippet` Clean; `updated` layouts `2006-01-02T15:04:05.0000000`, `2006-01-02T15:04:05`, RFC 3339; `type` into tags; `salary` free text ignored; Remote via `RemoteFromText(title, location, type)`.
- Filter: Refine.
- Info: KeyEnv, Homepage `https://jooble.org`, MinInterval 1 h, Attribution `Jobs by Jooble (jooble.org).`
- Test the key never shows: a 500 response, error string has no key; the handler asserts the key arrives in the path.

## sources_test.go (acceptance)

`package source_test`, blank-imports all built adapters (six, themuse is blocked; allowed in tests). `t.Setenv` the three key names to `""`, call `source.All(sourcetest.Client(t))`: exactly 4 sources, names in order, 2 errors, each `errors.Is(err, domain.ErrMissingKey)` and naming adzuna or jooble with the env names. Then set dummy keys: 6 sources, no errors. Every `Info()` has Name equal to its registry name, non-empty Homepage and Attribution, MinInterval at least 1 h.

## T11 README

`internal/source/README.md`, under 40 lines: the template above as steps (folder, New, init Register, toJob, Match or Refine, caps, fixtures, tests, Info with MinInterval and Attribution, KeyEnv and ErrMissingKey). No code longer than the init snippet.

## Order and logging

T1, T2, T3 in order. Then T4 to T10 in any order, T11 last, then sources_test.go goes with T11 (or the last adapter). After each task: one line in the P2 Log, `- 2026-12-17 T<n> done <short sha>: <what>, <N> tests pass, [VERIFY] <ok|changed|pending>`. The sha is the task's own commit, so add its log line in the next task's commit. Never amend. The last log line goes in a final `P2: log` commit.

When all tasks are logged: set Status `done <date> <sha>` in P2-sources.md and the PLAN.md index. Stop there. The planner runs /gate and the merges.

## Open questions

- O2 Jooble rate limit is not documented publicly. MinInterval 1 h and 8 calls per Search until known.
