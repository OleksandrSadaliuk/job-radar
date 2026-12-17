package sqlite

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func BenchmarkListFirstPageByScore(b *testing.B) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(b.TempDir(), "bench.db"))
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = s.Close() }()
	const total = 10000
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	jobs := make([]domain.Job, total)
	for i := range jobs {
		id := fmt.Sprintf("src:%d", i)
		jobs[i] = domain.Job{ID: id, Source: "src", ExternalID: id, Title: fmt.Sprintf("Developer %d", i),
			Company: fmt.Sprintf("Company %d", i), Description: "a long description of the role", PostedAt: base.Add(time.Duration(i) * time.Minute)}
	}
	if _, err := s.UpsertJobs(ctx, jobs); err != nil {
		b.Fatal(err)
	}
	for i := 0; i < total; i += 2 {
		sc := domain.Score{JobID: jobs[i].ID, Key: domain.ScoreKey{ContentHash: jobs[i].ID, ProfileHash: "p", Model: "m", PromptVersion: "v"},
			Value: i % 101, Verdict: domain.VerdictMaybe, Reasons: []string{"r"}, ScoredAt: base}
		if err := s.SaveScore(ctx, sc); err != nil {
			b.Fatal(err)
		}
	}
	filter := domain.JobFilter{States: []domain.JobState{domain.StateNew}, Sort: domain.SortScore, Limit: 50}
	for b.Loop() {
		views, err := s.ListJobs(ctx, filter)
		if err != nil || len(views) != 50 {
			b.Fatalf("views=%d err=%v", len(views), err)
		}
	}
}
