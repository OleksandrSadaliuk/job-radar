# P0 Foundation

Status: done 2026-12-17 9669623
Depends on: nothing. Owns: `go.mod`, `internal/domain/**`, `internal/config/**`, `.golangci.yml`, `.github/workflows/**`, `.gitignore`, `LICENSE`.
Suggested agent: Sonnet, effort medium.

## Goal

A compiling repo whose `internal/domain` package is the fixed contract for every later phase, with in-memory fakes and a shared Store contract test so P1 to P6 can be built and tested without each other.

## Tasks

- T1 `go mod init github.com/OleksandrSadaliuk/job-radar` (see Q2 in PLAN.md), `go 1.27`. Add `LICENSE` (MIT, Oleksandr Sadaliuk). Check: `go build ./...`.
- T2 `internal/domain`: the types and ports below, exactly. Check: `go vet ./...`.
- T3 `internal/domain/ids.go`: `JobID`, `DedupeKey`, `ContentHash`, `Profile.Hash`, as specified below. Table tests. Check: `go test ./internal/domain/...`.
- T4 `internal/domain/fake`: thread-safe in-memory `Store`, plus `Source`, `Scorer`, `Filter`, `Notifier`, `Runner`, `Clock`, and a `Jobs(n int) []domain.Job` builder. Check: tests for each.
- T5 `internal/domain/storetest`: `func Run(t *testing.T, open func(t *testing.T) domain.Store)` covering every Store method, including UpsertJobs returning only fresh jobs by ID and by DedupeKey, ListJobs filters and sort, settings defaults, run bookkeeping. `fake.Store` must pass it. Check: `go test ./internal/domain/...`.
- T6 `internal/config`: `DataDir()` (flag value, else `JOBRADAR_DATA`, else `os.UserConfigDir()/JobRadar`), `Secret(name string) (string, bool)` reading the environment only, `NewLogger(dir string, debug bool) *slog.Logger` writing JSON lines to `jobradar.log` with size rotation at 5 MB, keeping 3 files. Check: tests with `t.Setenv` and `t.TempDir`.
- T7 `.golangci.yml` (v2 format: errcheck, govet, staticcheck, revive, gocritic, unused, misspell) and `.github/workflows/ci.yml` running vet, lint, test on ubuntu-latest and windows-latest with cgo off. Check: `golangci-lint run` clean.

## Contracts

`internal/domain/types.go`:

```go
package domain

import "time"

type RemoteMode string

const (
	RemoteUnknown RemoteMode = "unknown"
	RemoteOnsite  RemoteMode = "onsite"
	RemoteHybrid  RemoteMode = "hybrid"
	RemoteFull    RemoteMode = "remote"
)

type Salary struct {
	Min      int
	Max      int
	Currency string
	Period   string
}

type Job struct {
	ID          string
	Source      string
	ExternalID  string
	URL         string
	Title       string
	Company     string
	Location    string
	Remote      RemoteMode
	Salary      *Salary
	Tags        []string
	Description string
	PostedAt    time.Time
	FetchedAt   time.Time
}

type Search struct {
	ID         int64
	Name       string
	Keywords   []string
	Exclude    []string
	Locations  []string
	RemoteOnly bool
	MaxAgeDays int
	Sources    []string
	Enabled    bool
}

type Profile struct {
	Title           string
	Summary         string
	Skills          []string
	YearsExperience int
	Locations       []string
	RemoteOK        bool
	MinSalary       *Salary
	MustHave        []string
	Avoid           []string
	AvoidCompanies  []string
}

type Verdict string

const (
	VerdictStrong Verdict = "strong"
	VerdictMaybe  Verdict = "maybe"
	VerdictSkip   Verdict = "skip"
)

type ScoreKey struct {
	ContentHash   string
	ProfileHash   string
	Model         string
	PromptVersion string
}

type Score struct {
	JobID     string
	Key       ScoreKey
	Value     int
	Verdict   Verdict
	Reasons   []string
	Matched   []string
	Missing   []string
	TokensIn  int
	TokensOut int
	ScoredAt  time.Time
}

type JobState string

const (
	StateNew     JobState = "new"
	StateSeen    JobState = "seen"
	StateSaved   JobState = "saved"
	StateApplied JobState = "applied"
	StateHidden   JobState = "hidden"
	StateFiltered JobState = "filtered"
)

const PrefilterModel = "prefilter"

type JobView struct {
	Job   Job
	Score *Score
	State JobState
}

type SortBy string

const (
	SortScore  SortBy = "score"
	SortPosted SortBy = "posted"
)

type JobFilter struct {
	States   []JobState
	MinScore int
	Text     string
	Source   string
	Sort     SortBy
	Limit    int
	Offset   int
}

type Run struct {
	ID         int64
	Trigger    string
	StartedAt  time.Time
	FinishedAt time.Time
	Fetched    int
	Fresh      int
	Filtered   int
	Scored     int
	Alerted    int
	Errors     []string
}

type Settings struct {
	Interval        time.Duration
	AlertMinScore   int
	MaxScoresPerRun int
	MaxScoresPerDay int
	Model           string
}

func DefaultSettings() Settings {
	return Settings{Interval: 6 * time.Hour, AlertMinScore: 80, MaxScoresPerRun: 50, MaxScoresPerDay: 300, Model: "gemini-3.1-flash-lite"}
}

type SourceInfo struct {
	Name        string
	Homepage    string
	KeyEnv      []string
	MinInterval time.Duration
	Attribution string
}
```

`internal/domain/ports.go`:

```go
package domain

import (
	"context"
	"time"
)

type Source interface {
	Info() SourceInfo
	Search(ctx context.Context, s Search) ([]Job, error)
}

type Filter interface {
	Keep(p Profile, s Search, j Job) (bool, string)
}

type Scorer interface {
	Model() string
	PromptVersion() string
	Score(ctx context.Context, p Profile, j Job) (Score, error)
}

type Notifier interface {
	Notify(ctx context.Context, matches []JobView) error
}

type Runner interface {
	RunNow(ctx context.Context, trigger string) (Run, error)
	Running() bool
}

type Clock interface {
	Now() time.Time
}

type JobStore interface {
	UpsertJobs(ctx context.Context, jobs []Job) ([]Job, error)
	GetJob(ctx context.Context, id string) (JobView, error)
	ListJobs(ctx context.Context, f JobFilter) ([]JobView, error)
	SetState(ctx context.Context, id string, s JobState) error
}

type ScoreStore interface {
	CachedScore(ctx context.Context, k ScoreKey) (Score, bool, error)
	SaveScore(ctx context.Context, s Score) error
	ScoresSince(ctx context.Context, t time.Time) (int, error)
}

type SearchStore interface {
	ListSearches(ctx context.Context) ([]Search, error)
	SaveSearch(ctx context.Context, s Search) (int64, error)
	DeleteSearch(ctx context.Context, id int64) error
}

type ProfileStore interface {
	GetProfile(ctx context.Context) (Profile, error)
	SaveProfile(ctx context.Context, p Profile) error
}

type SettingsStore interface {
	GetSettings(ctx context.Context) (Settings, error)
	SaveSettings(ctx context.Context, s Settings) error
}

type RunStore interface {
	StartRun(ctx context.Context, trigger string) (int64, error)
	FinishRun(ctx context.Context, r Run) error
	ListRuns(ctx context.Context, limit int) ([]Run, error)
	LastSourceRun(ctx context.Context, source string) (time.Time, error)
	MarkSourceRun(ctx context.Context, source string, at time.Time) error
}

type Store interface {
	JobStore
	ScoreStore
	SearchStore
	ProfileStore
	SettingsStore
	RunStore
	Close() error
}
```

`internal/domain/errors.go`: `ErrNotFound`, `ErrQuotaExhausted`, `ErrSourceUnavailable`, `ErrMissingKey`, all `errors.New`.

Semantics every implementation keeps:

- `JobID(source, externalID)`: `source + ":" + externalID`, lowercased.
- `DedupeKey(j)`: lowercased company and title with punctuation and repeated spaces removed, joined by `|`. Same job on two platforms gets one key.
- `ContentHash(j)`: SHA-256 hex of title, company, location and description, newline-joined.
- `Profile.Hash()`: SHA-256 hex of the JSON encoding of the profile with sorted slices.
- `UpsertJobs` stores all jobs and returns only those whose ID and DedupeKey were not stored before, in input order. New jobs get `StateNew`.
- `GetJob` and `GetProfile` on missing data return `ErrNotFound`. `GetSettings` with nothing saved returns `DefaultSettings()`.
- `ListJobs` returns the latest score per job; `MinScore` excludes unscored jobs when above 0; `Text` matches title, company or description, case-insensitive.
- `LastSourceRun` on a never-run source returns the zero time and no error.
- A job dropped by the prefilter gets `StateFiltered` and a Score with `Key.Model` = `PrefilterModel`, value 0, verdict skip and the reason in `Reasons`. `ScoresSince` counts only scores whose model is not `PrefilterModel`, so the Gemini budget counts billed calls only.
- Settled after P0 by the planner: `SaveSearch` with ID 0 creates and returns the new ID; with an existing ID it updates; with an unknown non-zero ID it returns `ErrNotFound`. `DeleteSearch` on a missing ID returns nil.
- Settled after P0: `SaveScore` replaces a score with the same JobID and Key; `CachedScore` returns the latest score saved for a key; `ListJobs` takes each job's latest score by `ScoredAt`. `ScoresSince` counts every stored non-prefilter score, including a cached score saved again for another job, so the budget errs on the safe side.
- Settled by the P0 gate: `DedupeKey` returns the job ID when the normalized company or title is empty. `VerdictFor(value)` in `domain` is the only score-to-verdict rule: 80 and up strong, 50 to 79 maybe, below 50 skip. `FinishRun` keeps the StartedAt and Trigger stored by `StartRun`. The log keeps one backup, `jobradar.log.1`, not three files.
- Settled after P0: `DedupeKey` turns every non-letter, non-digit into a space and collapses spaces, keeping Unicode letters. `config.DataDir(flagValue string) (string, error)`. `NewLogger` falls back to stderr when the log file cannot be opened.

## Acceptance

- `go vet ./...`, `golangci-lint run` and `go test ./...` green on Windows with `CGO_ENABLED=0`.
- `fake.Store` passes `storetest.Run`.
- `internal/domain` imports only the standard library.

## Out of scope

Any real adapter, SQL, HTTP server, UI or `main` beyond what `go build ./...` needs.

## Notes for the agent

- Copy the contract code as written; field and method names are what the other phases code against.
- Fakes are part of the contract: keep them simple, deterministic and safe for concurrent use. `fake.Scorer` scores by overlap between profile skills and job text so tests read naturally.

## Contract requests

None.

## Log
- 2026-12-17 T1 done 174ab37: module, go 1.27, MIT license
- 2026-12-17 T2 done afa630f: domain types, ports, errors
- 2026-12-17 T3 done c16fbbe: ids and hashes, table tests pass
- 2026-12-17 T4 done b257cee: fakes for every port, tests per fake pass
- 2026-12-17 T5 done b7426ea: storetest.Run, fake.Store passes 29 contract cases
- 2026-12-17 T6 done 41f936f: DataDir, Secret, rotating JSON logger, tests pass
- 2026-12-17 T7 done 9669623: golangci-lint v2 config, CI on ubuntu and windows, lint clean
- 2026-12-17 T5b done 5925489: SaveSearch unknown ID is ErrNotFound, contract cases for delete-missing and shared score key
