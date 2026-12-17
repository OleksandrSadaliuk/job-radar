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
