package fake

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Scorer struct {
	ModelName string
	Version   string
	Err       error
	Clock     domain.Clock

	mu    sync.Mutex
	calls int
}

var _ domain.Scorer = (*Scorer)(nil)

func (s *Scorer) Model() string {
	if s.ModelName == "" {
		return "fake-model"
	}
	return s.ModelName
}

func (s *Scorer) PromptVersion() string {
	if s.Version == "" {
		return "v1"
	}
	return s.Version
}

func (s *Scorer) Calls() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func (s *Scorer) Score(ctx context.Context, p domain.Profile, j domain.Job) (domain.Score, error) {
	if err := ctx.Err(); err != nil {
		return domain.Score{}, err
	}
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	if s.Err != nil {
		return domain.Score{}, s.Err
	}
	text := strings.ToLower(j.Title + "\n" + j.Description + "\n" + strings.Join(j.Tags, "\n"))
	var matched, missing []string
	for _, skill := range p.Skills {
		if strings.Contains(text, strings.ToLower(skill)) {
			matched = append(matched, skill)
		} else {
			missing = append(missing, skill)
		}
	}
	value := 0
	if len(p.Skills) > 0 {
		value = 100 * len(matched) / len(p.Skills)
	}
	sc := domain.Score{
		JobID: j.ID,
		Key: domain.ScoreKey{
			ContentHash:   domain.ContentHash(j),
			ProfileHash:   p.Hash(),
			Model:         s.Model(),
			PromptVersion: s.PromptVersion(),
		},
		Value:     value,
		Verdict:   verdictFor(value),
		Reasons:   []string{"skill overlap " + strconv.Itoa(len(matched)) + " of " + strconv.Itoa(len(p.Skills))},
		Matched:   matched,
		Missing:   missing,
		TokensIn:  100,
		TokensOut: 20,
	}
	if s.Clock != nil {
		sc.ScoredAt = s.Clock.Now()
	}
	return sc, nil
}

func verdictFor(value int) domain.Verdict {
	switch {
	case value >= 70:
		return domain.VerdictStrong
	case value >= 40:
		return domain.VerdictMaybe
	default:
		return domain.VerdictSkip
	}
}
