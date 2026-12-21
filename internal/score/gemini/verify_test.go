package gemini

import (
	"bytes"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func TestVerifyDropsClaimedSkills(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	p := domain.Profile{Skills: []string{"Go", "Node.js", "C"}}
	got := verify(log, p, reply{
		Score:   85,
		Verdict: "strong",
		Matched: []string{"go", "NodeJS", "Kubernetes", "C++", "GO"},
		Missing: []string{"Terraform", "kubernetes"},
	})
	if !slices.Equal(got.Matched, []string{"Go", "Node.js"}) {
		t.Fatalf("matched = %v", got.Matched)
	}
	if !slices.Equal(got.Missing, []string{"Terraform", "kubernetes", "C++"}) {
		t.Fatalf("missing = %v", got.Missing)
	}
	if !strings.Contains(logs.String(), "skill=Kubernetes") || !strings.Contains(logs.String(), "skill=C++") {
		t.Fatalf("logs = %s", logs.String())
	}
}

func TestVerifyClampsAndFixesVerdict(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	tests := []struct {
		in      reply
		score   int
		verdict string
	}{
		{reply{Score: 140, Verdict: "skip"}, 100, "strong"},
		{reply{Score: -5, Verdict: "strong"}, 0, "skip"},
		{reply{Score: 65, Verdict: "strong"}, 65, "maybe"},
		{reply{Score: 80, Verdict: "strong"}, 80, "strong"},
	}
	for _, tt := range tests {
		got := verify(log, domain.Profile{}, tt.in)
		if got.Score != tt.score || got.Verdict != tt.verdict {
			t.Errorf("verify(%+v) = %d %s, want %d %s", tt.in, got.Score, got.Verdict, tt.score, tt.verdict)
		}
	}
}

func TestVerifyCapsReasons(t *testing.T) {
	got := verify(slog.New(slog.DiscardHandler), domain.Profile{}, reply{Reasons: []string{"a", "b", "c", "d"}})
	if len(got.Reasons) != maxReasons {
		t.Fatalf("reasons = %v", got.Reasons)
	}
}
