package desktop

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

type sent struct{ title, body string }

func alertsFor(err error) (Alerts, *[]sent, *bytes.Buffer) {
	var got []sent
	var logs bytes.Buffer
	a := Alerts{
		Send: func(title, body string) error {
			got = append(got, sent{title, body})
			return err
		},
		Log: slog.New(slog.NewTextHandler(&logs, nil)),
	}
	return a, &got, &logs
}

func views(scores ...int) []domain.JobView {
	jobs := fake.Jobs(len(scores))
	out := make([]domain.JobView, len(scores))
	for i, s := range scores {
		out[i] = domain.JobView{Job: jobs[i], Score: &domain.Score{Value: s}}
	}
	return out
}

func TestAlertsManyMatches(t *testing.T) {
	a, got, _ := alertsFor(nil)
	vs := views(95, 85, 80)
	if err := a.Notify(context.Background(), vs); err != nil {
		t.Fatal(err)
	}
	want := sent{"JobRadar: 3 strong matches", vs[0].Job.Title + " at " + vs[0].Job.Company + " (95)\n+2 more"}
	if len(*got) != 1 || (*got)[0] != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}

func TestAlertsOneMatch(t *testing.T) {
	a, got, _ := alertsFor(nil)
	vs := views(90)
	if err := a.Notify(context.Background(), vs); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 || (*got)[0].title != "JobRadar: 1 strong match" || strings.Contains((*got)[0].body, "more") {
		t.Errorf("got %+v", *got)
	}
}

func TestAlertsNoCompany(t *testing.T) {
	a, got, _ := alertsFor(nil)
	vs := views(90)
	vs[0].Job.Company = ""
	if err := a.Notify(context.Background(), vs); err != nil {
		t.Fatal(err)
	}
	if want := vs[0].Job.Title + " (90)"; len(*got) != 1 || (*got)[0].body != want {
		t.Errorf("got %+v, want body %q", *got, want)
	}
}

func TestAlertsNoMatches(t *testing.T) {
	a, got, _ := alertsFor(nil)
	if err := a.Notify(context.Background(), nil); err != nil || len(*got) != 0 {
		t.Errorf("err=%v got=%+v", err, *got)
	}
}

func TestAlertsSendErrorIsLogged(t *testing.T) {
	a, _, logs := alertsFor(errors.New("no toast"))
	if err := a.Notify(context.Background(), views(90)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(logs.String(), "no toast") {
		t.Errorf("logs = %q", logs.String())
	}
}
