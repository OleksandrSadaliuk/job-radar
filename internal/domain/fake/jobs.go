package fake

import (
	"strconv"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

var jobsEpoch = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func Jobs(n int) []domain.Job {
	out := make([]domain.Job, 0, max(n, 0))
	for i := 1; i <= n; i++ {
		external := strconv.Itoa(i)
		out = append(out, domain.Job{
			ID:          domain.JobID("fake", external),
			Source:      "fake",
			ExternalID:  external,
			URL:         "https://example.test/jobs/" + external,
			Title:       "Job " + external,
			Company:     "Company " + external,
			Location:    "Remote",
			Remote:      domain.RemoteFull,
			Tags:        []string{"tag" + external},
			Description: "Description of job " + external,
			PostedAt:    jobsEpoch.Add(-time.Duration(i) * time.Hour),
			FetchedAt:   jobsEpoch,
		})
	}
	return out
}
