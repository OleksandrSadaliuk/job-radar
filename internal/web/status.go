package web

import (
	"context"
	"net/http"
	"time"
)

const runTick = "run-tick"

type statusView struct {
	Running bool
	Next    time.Time
}

func (s *Server) statusView(started bool) statusView {
	v := statusView{Running: started || s.busy.Load() || s.d.Runner.Running()}
	if s.d.NextRun != nil {
		v.Next = s.d.NextRun()
	}
	return v
}

func (s *Server) status(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("HX-Trigger", runTick)
	s.write(w, http.StatusOK, s.base, "status", s.statusView(false))
}

func (s *Server) startRun(ctx context.Context) {
	if s.d.Runner.Running() || !s.busy.CompareAndSwap(false, true) {
		return
	}
	ctx = context.WithoutCancel(ctx)
	go func() {
		defer s.busy.Store(false)
		if _, err := s.d.Runner.RunNow(ctx, "ui"); err != nil {
			s.d.Log.Warn("run now", "err", err)
		}
	}()
}

func (s *Server) runNow(w http.ResponseWriter, r *http.Request) {
	s.startRun(r.Context())
	if r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-Boosted") != "true" {
		w.Header().Set("HX-Trigger", runTick)
		s.write(w, http.StatusOK, s.base, "status", s.statusView(true))
		return
	}
	http.Redirect(w, r, back(r, "/"), http.StatusSeeOther)
}
