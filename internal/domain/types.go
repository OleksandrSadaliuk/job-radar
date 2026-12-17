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
	StateNew      JobState = "new"
	StateSeen     JobState = "seen"
	StateSaved    JobState = "saved"
	StateApplied  JobState = "applied"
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
