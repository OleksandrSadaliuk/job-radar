package web

import (
	"context"
	"net/http"
	"time"
)

type statusView struct {
	Running bool
	Next    time.Time
}

func (s *Server) statusView(started bool) statusView {
	v := statusView{Running: started || s.d.Runner.Running()}
	if s.d.NextRun != nil {
		v.Next = s.d.NextRun()
	}
	return v
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	s.write(w, http.StatusOK, s.base, "status", s.statusView(false))
}

func (s *Server) startRun(ctx context.Context) {
	if s.d.Runner.Running() {
		return
	}
	ctx = context.WithoutCancel(ctx)
	go func() {
		if _, err := s.d.Runner.RunNow(ctx, "ui"); err != nil {
			s.d.Log.Warn("run now", "err", err)
		}
	}()
}

func (s *Server) runNow(w http.ResponseWriter, r *http.Request) {
	s.startRun(r.Context())
	if r.Header.Get("HX-Request") == "true" {
		s.write(w, http.StatusOK, s.base, "status", s.statusView(true))
		return
	}
	http.Redirect(w, r, back(r, "/"), http.StatusSeeOther)
}
