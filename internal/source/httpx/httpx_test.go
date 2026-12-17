package httpx_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
)

type payload struct {
	Name string `json:"name"`
}

type recorder struct{ delays []time.Duration }

func (r *recorder) sleep(_ context.Context, d time.Duration) error {
	r.delays = append(r.delays, d)
	return nil
}

func newClient(r *recorder) *httpx.Client {
	return httpx.New("1.2.3", httpx.WithSleep(r.sleep))
}

func TestGetJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("User-Agent"), "JobRadar/1.2.3 (+https://github.com/OleksandrSadaliuk/job-radar)"; got != want {
			t.Errorf("User-Agent = %q, want %q", got, want)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q", got)
		}
		_, _ = w.Write([]byte(`{"name":"x"}`))
	}))
	defer srv.Close()
	var out payload
	if err := newClient(&recorder{}).GetJSON(context.Background(), srv.URL, &out); err != nil {
		t.Fatal(err)
	}
	if out.Name != "x" {
		t.Errorf("name = %q", out.Name)
	}
}

func TestPostJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s", r.Method)
		}
		if got := r.Header.Get("Content-Type"); got != "application/json" {
			t.Errorf("Content-Type = %q", got)
		}
		var in payload
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Name != "in" {
			t.Errorf("body = %+v, err %v", in, err)
		}
		_, _ = w.Write([]byte(`{"name":"out"}`))
	}))
	defer srv.Close()
	var out payload
	if err := newClient(&recorder{}).PostJSON(context.Background(), srv.URL, payload{Name: "in"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.Name != "out" {
		t.Errorf("name = %q", out.Name)
	}
}

func TestRetryAfterThenSuccess(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"name":"ok"}`))
	}))
	defer srv.Close()
	rec := &recorder{}
	var out payload
	if err := newClient(rec).GetJSON(context.Background(), srv.URL, &out); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 {
		t.Errorf("calls = %d", calls.Load())
	}
	if len(rec.delays) != 1 || rec.delays[0] != 2*time.Second {
		t.Errorf("delays = %v", rec.delays)
	}
}

func TestServerErrorExhaustsTries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	rec := &recorder{}
	err := newClient(rec).GetJSON(context.Background(), srv.URL, &payload{})
	if calls.Load() != 3 {
		t.Errorf("calls = %d", calls.Load())
	}
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Errorf("err = %v", err)
	}
	var se *httpx.StatusError
	if !errors.As(err, &se) || se.Code != 503 {
		t.Errorf("status error = %v", se)
	}
	if len(rec.delays) != 2 || rec.delays[0] != time.Second || rec.delays[1] != 2*time.Second {
		t.Errorf("delays = %v", rec.delays)
	}
}

func TestNotFoundFailsAtOnce(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	rec := &recorder{}
	err := newClient(rec).GetJSON(context.Background(), srv.URL, &payload{})
	if calls.Load() != 1 || len(rec.delays) != 0 {
		t.Errorf("calls = %d, delays = %v", calls.Load(), rec.delays)
	}
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func TestHugeRetryAfterStopsNow(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	rec := &recorder{}
	err := newClient(rec).GetJSON(context.Background(), srv.URL, &payload{})
	if calls.Load() != 1 || len(rec.delays) != 0 {
		t.Errorf("calls = %d, delays = %v", calls.Load(), rec.delays)
	}
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func TestMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"name":`))
	}))
	defer srv.Close()
	err := newClient(&recorder{}).GetJSON(context.Background(), srv.URL, &payload{})
	if !errors.Is(err, domain.ErrSourceUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func TestSecretsNeverInErrors(t *testing.T) {
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer failing.Close()
	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	closedURL := closed.URL
	closed.Close()
	for name, base := range map[string]string{"500": failing.URL, "closed": closedURL} {
		t.Run(name, func(t *testing.T) {
			err := newClient(&recorder{}).GetJSON(context.Background(), base+"/api/SECRET123?app_key=SECRET456", &payload{})
			if err == nil {
				t.Fatal("want error")
			}
			if msg := err.Error(); strings.Contains(msg, "SECRET123") || strings.Contains(msg, "SECRET456") {
				t.Errorf("error leaks secret: %v", err)
			}
			if !errors.Is(err, domain.ErrSourceUnavailable) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestCancelledDuringSleep(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	c := httpx.New("t", httpx.WithSleep(func(ctx context.Context, _ time.Duration) error {
		cancel()
		return ctx.Err()
	}))
	err := c.GetJSON(ctx, srv.URL, &payload{})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestNoSleepReturnsContextError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	if err := httpx.NoSleep(ctx, time.Hour); err != nil {
		t.Errorf("err = %v", err)
	}
	cancel()
	if err := httpx.NoSleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}
