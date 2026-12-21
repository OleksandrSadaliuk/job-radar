package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

func fakeGemini(t *testing.T, r reply) *httptest.Server {
	t.Helper()
	text, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{
		"candidates":    []any{map[string]any{"content": map[string]any{"parts": []any{map[string]string{"text": string(text)}}}, "finishReason": "STOP"}},
		"usageMetadata": map[string]int{"promptTokenCount": 900, "candidatesTokenCount": 80},
	})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models/"+domain.DefaultSettings().Model+":generateContent" {
			t.Errorf("path %s", r.URL.Path)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestScorer(t *testing.T, srv *httptest.Server, clock domain.Clock) *Scorer {
	t.Helper()
	s, err := New(Options{Key: "k", BaseURL: srv.URL, HTTP: srv.Client(), Clock: clock,
		Sleep: func(context.Context, time.Duration) error { return nil }, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestScorerAdversarialSkillClaim(t *testing.T) {
	srv := fakeGemini(t, reply{Score: 90, Verdict: "strong", Reasons: []string{"great"}, Matched: []string{"Go", "Kubernetes"}, Missing: []string{}})
	now := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	s := newTestScorer(t, srv, fake.NewClock(now))
	p := domain.Profile{Skills: []string{"Go", "PostgreSQL"}}
	j := domain.Job{ID: "adzuna:9", Title: "Platform engineer", Description: "Kubernetes required."}
	got, err := s.Score(context.Background(), p, j)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(got.Matched, "Kubernetes") || !slices.Contains(got.Missing, "Kubernetes") {
		t.Fatalf("matched %v missing %v", got.Matched, got.Missing)
	}
	want := domain.ScoreKey{ContentHash: domain.ContentHash(j), ProfileHash: p.Hash(), Model: domain.DefaultSettings().Model, PromptVersion: PromptVersion}
	if got.Key != want || got.JobID != j.ID || !got.ScoredAt.Equal(now) {
		t.Fatalf("score = %+v", got)
	}
	if got.Value != 90 || got.Verdict != domain.VerdictStrong || got.TokensIn != 900 || got.TokensOut != 80 {
		t.Fatalf("score = %+v", got)
	}
	if s.Model() != want.Model || s.PromptVersion() != PromptVersion {
		t.Fatal("Model or PromptVersion mismatch")
	}
}

func TestScorerDailyCap(t *testing.T) {
	srv := fakeGemini(t, reply{Score: 40, Verdict: "skip"})
	s, err := New(Options{Key: "k", BaseURL: srv.URL, HTTP: srv.Client(), DailyCap: 1,
		Sleep: func(context.Context, time.Duration) error { return nil }, Logger: slog.New(slog.DiscardHandler)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Score(context.Background(), domain.Profile{}, domain.Job{ID: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Score(context.Background(), domain.Profile{}, domain.Job{ID: "b"}); !errors.Is(err, domain.ErrQuotaExhausted) {
		t.Fatalf("err = %v", err)
	}
}

func TestNewMissingKey(t *testing.T) {
	t.Setenv(KeyEnv, "")
	if _, err := New(Options{}); !errors.Is(err, domain.ErrMissingKey) {
		t.Fatalf("err = %v", err)
	}
}

func TestNewKeyFromEnv(t *testing.T) {
	t.Setenv(KeyEnv, "env-key")
	s, err := New(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if s.client.key != "env-key" || s.client.baseURL != defaultBaseURL || s.pace.interval != DefaultMinInterval {
		t.Fatalf("scorer = %+v", s.client)
	}
}
