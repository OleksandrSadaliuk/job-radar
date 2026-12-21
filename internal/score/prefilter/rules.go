package prefilter

import (
	"strings"
	"time"
	"unicode"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Rules struct {
	Clock domain.Clock
}

var _ domain.Filter = Rules{}

func (r Rules) Keep(p domain.Profile, s domain.Search, j domain.Job) (bool, string) {
	title := words(j.Title)
	if w, ok := firstHit(title, p.Avoid); ok {
		return false, "avoid word in title: " + w
	}
	if w, ok := firstHit(title, s.Exclude); ok {
		return false, "excluded word in title: " + w
	}
	company := words(j.Company)
	for _, c := range p.AvoidCompanies {
		if company != "" && words(c) == company {
			return false, "avoided company: " + j.Company
		}
	}
	if len(p.MustHave) > 0 {
		all := words(strings.Join(append([]string{j.Title, j.Description}, j.Tags...), " "))
		if _, ok := firstHit(all, p.MustHave); !ok {
			return false, "no must-have skill"
		}
	}
	if !locationOK(p, j) {
		return false, "location not wanted: " + j.Location
	}
	if s.MaxAgeDays > 0 && !j.PostedAt.IsZero() {
		now := time.Now()
		if r.Clock != nil {
			now = r.Clock.Now()
		}
		if now.Sub(j.PostedAt) > time.Duration(s.MaxAgeDays)*24*time.Hour {
			return false, "older than max age"
		}
	}
	return true, ""
}

func locationOK(p domain.Profile, j domain.Job) bool {
	if len(p.Locations) == 0 || j.Location == "" {
		return true
	}
	if p.RemoteOK && j.Remote == domain.RemoteFull {
		return true
	}
	_, ok := firstHit(words(j.Location), p.Locations)
	return ok
}

func firstHit(text string, needles []string) (string, bool) {
	if text == "" {
		return "", false
	}
	padded := " " + text + " "
	for _, n := range needles {
		if w := words(n); w != "" && strings.Contains(padded, " "+w+" ") {
			return n, true
		}
	}
	return "", false
}

func words(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#'
	}), " ")
}
