package source

import (
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const MaxQueries = 3

func RemoteFromText(parts ...string) domain.RemoteMode {
	text := normalize(strings.Join(parts, " "))
	if strings.Contains(text, " hybrid ") {
		return domain.RemoteHybrid
	}
	for _, w := range []string{"remote", "anywhere", "worldwide", "work from home"} {
		if strings.Contains(text, " "+w+" ") {
			return domain.RemoteFull
		}
	}
	return domain.RemoteUnknown
}

func ParseTime(s string, layouts ...string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.UTC); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

func Queries(keywords []string, limit int) []string {
	var out []string
	for _, k := range keywords {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		out = append(out, k)
		if len(out) == limit {
			break
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func Unique(jobs []domain.Job) []domain.Job {
	seen := make(map[string]struct{}, len(jobs))
	out := make([]domain.Job, 0, len(jobs))
	for _, j := range jobs {
		if _, dup := seen[j.ID]; dup {
			continue
		}
		seen[j.ID] = struct{}{}
		out = append(out, j)
	}
	return out
}

func JoinTags(parts ...string) []string {
	seen := make(map[string]struct{}, len(parts))
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		key := strings.ToLower(p)
		if p == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, p)
	}
	return out
}

func SalaryPeriod(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "hourly", "hour":
		return "hour"
	case "daily", "day":
		return "day"
	case "weekly", "week":
		return "week"
	case "monthly", "month":
		return "month"
	default:
		return "year"
	}
}
