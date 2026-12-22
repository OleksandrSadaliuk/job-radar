package web

import (
	"fmt"
	"html/template"
	"slices"
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var funcs = template.FuncMap{
	"age":      age,
	"when":     func(t time.Time) string { return when(t, "2006-01-02 15:04") },
	"clock":    func(t time.Time) string { return when(t, "Mon 15:04") },
	"lines":    func(l []string) string { return strings.Join(l, "\n") },
	"has":      slices.Contains[[]string],
	"badge":    badge,
	"filtered": isPrefilter,
	"salary":   salary,
	"took":     took,
	"navItems": func() [][2]string { return nav },
	"blips":    blips,
	"spots":    spots,
	"ready":    ready,
	"palettes": func() [][2]string { return palettes },
	"themes":   func() [][2]string { return themes },
}

var nav = [][2]string{
	{"/setup", "Setup"},
	{"/", "Inbox"}, {"/saved", "Saved"}, {"/applied", "Applied"}, {"/filtered", "Filtered"},
	{"/searches", "Searches"}, {"/profile", "Profile"}, {"/settings", "Settings"}, {"/runs", "Runs"}, {"/sources", "Sources"},
}

func age(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(0, int(d.Minutes())))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

func when(t time.Time, layout string) string {
	if t.IsZero() {
		return "never"
	}
	return t.Local().Format(layout)
}

func took(r domain.Run) string {
	if r.FinishedAt.IsZero() {
		return "running"
	}
	return r.FinishedAt.Sub(r.StartedAt).Round(time.Second).String()
}

func isPrefilter(sc *domain.Score) bool {
	return sc != nil && sc.Key.Model == domain.PrefilterModel
}

func badge(sc *domain.Score) string {
	switch {
	case sc == nil:
		return "none"
	case isPrefilter(sc):
		return "filtered"
	default:
		return string(sc.Verdict)
	}
}

func salary(s *domain.Salary) string {
	if s == nil {
		return ""
	}
	var amount string
	switch {
	case s.Min > 0 && s.Max > 0 && s.Min != s.Max:
		amount = fmt.Sprintf("%d-%d", s.Min, s.Max)
	case s.Max > 0:
		amount = fmt.Sprint(s.Max)
	default:
		amount = fmt.Sprint(s.Min)
	}
	return strings.TrimSpace(strings.Join([]string{amount, s.Currency, s.Period}, " "))
}
