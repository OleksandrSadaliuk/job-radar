package source

import (
	"strings"
	"time"
	"unicode"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var anywhereWords = []string{"worldwide", "anywhere", "global"}

func normalize(s string) string {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#'
	})
	return " " + strings.Join(words, " ") + " "
}

func hits(text, keyword string) bool {
	return strings.Contains(normalize(text), normalize(keyword))
}

func hitsAny(text string, keywords []string) bool {
	for _, k := range keywords {
		if hits(text, k) {
			return true
		}
	}
	return false
}

func Match(s domain.Search, j domain.Job, now time.Time) bool {
	return keywordHit(s, j) && Refine(s, j, now)
}

func keywordHit(s domain.Search, j domain.Job) bool {
	if len(s.Keywords) == 0 {
		return true
	}
	return hitsAny(j.Title, s.Keywords) ||
		hitsAny(strings.Join(j.Tags, " "), s.Keywords) ||
		hitsAny(j.Description, s.Keywords)
}

func Refine(s domain.Search, j domain.Job, now time.Time) bool {
	if hitsAny(j.Title, s.Exclude) {
		return false
	}
	if s.RemoteOnly && j.Remote != domain.RemoteFull {
		return false
	}
	if !locationOK(s.Locations, j) {
		return false
	}
	if s.MaxAgeDays > 0 && !j.PostedAt.IsZero() && j.PostedAt.Before(now.AddDate(0, 0, -s.MaxAgeDays)) {
		return false
	}
	return true
}

func locationOK(locations []string, j domain.Job) bool {
	if len(locations) == 0 {
		return true
	}
	if hitsAny(j.Location, locations) {
		return true
	}
	for _, l := range locations {
		if strings.TrimSpace(j.Location) != "" && hits(l, j.Location) {
			return true
		}
	}
	if j.Remote != domain.RemoteFull {
		return false
	}
	return strings.TrimSpace(j.Location) == "" || hitsAny(j.Location, anywhereWords)
}
