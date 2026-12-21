package gemini

import (
	"log/slog"
	"strings"
	"unicode"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const maxReasons = 3

func verify(log *slog.Logger, p domain.Profile, r reply) reply {
	skills := make(map[string]string, len(p.Skills))
	for _, s := range p.Skills {
		skills[skillKey(s)] = s
	}
	seen := map[string]bool{}
	var matched []string
	missing := r.Missing
	for _, m := range r.Matched {
		key := skillKey(m)
		skill, ok := skills[key]
		if !ok {
			log.Warn("gemini claimed a skill the profile lacks", "skill", m)
			if !containsKey(missing, key) {
				missing = append(missing, m)
			}
			continue
		}
		if !seen[key] {
			seen[key] = true
			matched = append(matched, skill)
		}
	}
	r.Matched = matched
	r.Missing = missing
	r.Score = max(0, min(100, r.Score))
	if v := domain.VerdictFor(r.Score); string(v) != r.Verdict {
		log.Debug("gemini verdict corrected", "verdict", r.Verdict, "score", r.Score)
		r.Verdict = string(v)
	}
	if len(r.Reasons) > maxReasons {
		r.Reasons = r.Reasons[:maxReasons]
	}
	return r
}

func skillKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' || r == '#' {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func containsKey(list []string, key string) bool {
	for _, s := range list {
		if skillKey(s) == key {
			return true
		}
	}
	return false
}
