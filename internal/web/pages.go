package web

import (
	"net/http"
	"os"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

func (s *Server) runs(w http.ResponseWriter, r *http.Request) {
	runs, err := s.d.Store.ListRuns(r.Context(), 50)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.render(w, r, http.StatusOK, "runs", page{Title: "Runs", Data: runs})
}

type sourceRow struct {
	domain.SourceInfo
	Last     time.Time
	Disabled string
}

func (s *Server) sources(w http.ResponseWriter, r *http.Request) {
	rows := make([]sourceRow, 0, len(s.d.Sources))
	for _, src := range s.d.Sources {
		last, err := s.d.Store.LastSourceRun(r.Context(), src.Name)
		if err != nil {
			s.fail(w, err)
			return
		}
		row := sourceRow{SourceInfo: src, Last: last}
		for _, k := range src.KeyEnv {
			if os.Getenv(k) == "" {
				row.Disabled = "missing " + k
				break
			}
		}
		rows = append(rows, row)
	}
	s.render(w, r, http.StatusOK, "sources", page{Title: "Sources", Data: rows})
}
