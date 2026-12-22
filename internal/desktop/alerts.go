package desktop

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/gen2brain/beeep"
)

type Alerts struct {
	Send func(title, body string) error
	Log  *slog.Logger
}

var _ domain.Notifier = Alerts{}

func NewAlerts(log *slog.Logger) Alerts {
	beeep.AppName = "JobRadar"
	return Alerts{
		Send: func(title, body string) error { return beeep.Notify(title, body, trayPNG) },
		Log:  log,
	}
}

func (a Alerts) Notify(_ context.Context, matches []domain.JobView) error {
	if len(matches) == 0 {
		return nil
	}
	top := matches[0]
	for _, m := range matches[1:] {
		if score(m) > score(top) {
			top = m
		}
	}
	title := "JobRadar: 1 strong match"
	if len(matches) > 1 {
		title = fmt.Sprintf("JobRadar: %d strong matches", len(matches))
	}
	body := fmt.Sprintf("%s (%d)", top.Job.Title, score(top))
	if top.Job.Company != "" {
		body = fmt.Sprintf("%s at %s (%d)", top.Job.Title, top.Job.Company, score(top))
	}
	if len(matches) > 1 {
		body += fmt.Sprintf("\n+%d more", len(matches)-1)
	}
	if err := a.Send(title, body); err != nil {
		a.Log.Warn("desktop alert failed", "err", err)
	}
	return nil
}

func score(v domain.JobView) int {
	if v.Score == nil {
		return 0
	}
	return v.Score.Value
}
