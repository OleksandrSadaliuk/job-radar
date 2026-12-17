package fake

import (
	"strings"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type Filter struct{}

var _ domain.Filter = Filter{}

func (Filter) Keep(p domain.Profile, _ domain.Search, j domain.Job) (bool, string) {
	for _, company := range p.AvoidCompanies {
		if strings.EqualFold(company, j.Company) {
			return false, "avoided company " + company
		}
	}
	title := strings.ToLower(j.Title)
	for _, term := range p.Avoid {
		if term != "" && strings.Contains(title, strings.ToLower(term)) {
			return false, "avoided term " + term
		}
	}
	return true, ""
}
