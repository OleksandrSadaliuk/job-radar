package gemini

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/config"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	KeyEnv             = "GEMINI_API_KEY"
	DefaultMinInterval = 4 * time.Second
	httpTimeout        = 90 * time.Second
)

type Options struct {
	Key         string
	Model       string
	BaseURL     string
	HTTP        *http.Client
	Clock       domain.Clock
	Sleep       func(context.Context, time.Duration) error
	MinInterval time.Duration
	DailyCap    int
	Logger      *slog.Logger
}

type Scorer struct {
	client client
	pace   *pacer
	clock  domain.Clock
	log    *slog.Logger
}

var _ domain.Scorer = (*Scorer)(nil)

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func New(o Options) (*Scorer, error) {
	if o.Key == "" {
		o.Key, _ = config.Secret(KeyEnv)
	}
	if o.Key == "" {
		return nil, fmt.Errorf("gemini: %s not set: %w", KeyEnv, domain.ErrMissingKey)
	}
	if o.Model == "" {
		o.Model = domain.DefaultSettings().Model
	}
	if o.BaseURL == "" {
		o.BaseURL = defaultBaseURL
	}
	if o.HTTP == nil {
		o.HTTP = &http.Client{Timeout: httpTimeout}
	}
	if o.Clock == nil {
		o.Clock = systemClock{}
	}
	if o.Sleep == nil {
		o.Sleep = timerSleep
	}
	if o.MinInterval == 0 {
		o.MinInterval = DefaultMinInterval
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return &Scorer{
		client: client{key: o.Key, model: o.Model, baseURL: o.BaseURL, http: o.HTTP, sleep: o.Sleep},
		pace:   &pacer{clock: o.Clock, sleep: o.Sleep, interval: o.MinInterval, dailyCap: o.DailyCap},
		clock:  o.Clock,
		log:    o.Logger,
	}, nil
}

func (s *Scorer) Model() string { return s.client.model }

func (s *Scorer) PromptVersion() string { return PromptVersion }

func (s *Scorer) Score(ctx context.Context, p domain.Profile, j domain.Job) (domain.Score, error) {
	body, err := buildRequest(p, j)
	if err != nil {
		return domain.Score{}, fmt.Errorf("gemini: build request: %w", err)
	}
	if err := s.pace.wait(ctx); err != nil {
		return domain.Score{}, err
	}
	r, u, err := s.client.generate(ctx, body)
	if err != nil {
		return domain.Score{}, fmt.Errorf("score %s: %w", j.ID, err)
	}
	r = verify(s.log.With("job", j.ID), p, r)
	return domain.Score{
		JobID: j.ID,
		Key: domain.ScoreKey{
			ContentHash:   domain.ContentHash(j),
			ProfileHash:   p.Hash(),
			Model:         s.client.model,
			PromptVersion: PromptVersion,
		},
		Value:     r.Score,
		Verdict:   domain.Verdict(r.Verdict),
		Reasons:   r.Reasons,
		Matched:   r.Matched,
		Missing:   r.Missing,
		TokensIn:  u.in,
		TokensOut: u.out,
		ScoredAt:  s.clock.Now(),
	}, nil
}
