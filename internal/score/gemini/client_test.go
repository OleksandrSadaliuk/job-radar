package gemini

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	okReply = `{"candidates":[{"content":{"parts":[{"text":"{\"score\":72,\"verdict\":\"maybe\",\"reasons\":[\"Go fits\"],\"matched\":[\"Go\"],\"missing\":[\"Kubernetes\"]}"}]},"finishReason":"STOP"}],` +
		`"usageMetadata":{"promptTokenCount":400,"candidatesTokenCount":50,"thoughtsTokenCount":7}}`
	dailyQuota = `{"error":{"code":429,"message":"quota","status":"RESOURCE_EXHAUSTED","details":[` +
		`{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier"}]},` +
		`{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"40s"}]}}`
	minuteQuota = `{"error":{"code":429,"message":"quota","status":"RESOURCE_EXHAUSTED","details":[` +
		`{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"GenerateRequestsPerMinutePerProjectPerModel-FreeTier"}]},` +
		`{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"31s"}]}}`
)

type step struct {
	status int
	body   string
}

func serve(t *testing.T, steps ...step) (*client, *int32, *[]time.Duration) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		if r.Method != http.MethodPost || r.URL.Path != "/models/test-model:generateContent" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "test-key" || r.URL.RawQuery != "" {
			t.Errorf("key not sent in header only")
		}
		if b, _ := io.ReadAll(r.Body); string(b) != `{"x":1}` {
			t.Errorf("body = %s", b)
		}
		s := steps[min(int(n), len(steps))-1]
		w.WriteHeader(s.status)
		_, _ = io.WriteString(w, s.body)
	}))
	t.Cleanup(srv.Close)
	var slept []time.Duration
	c := &client{key: "test-key", model: "test-model", baseURL: srv.URL, http: srv.Client(),
		sleep: func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil }}
	return c, &calls, &slept
}

func TestGenerateSuccess(t *testing.T) {
	c, _, _ := serve(t, step{200, okReply})
	r, u, err := c.generate(context.Background(), []byte(`{"x":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if r.Score != 72 || r.Verdict != "maybe" || len(r.Matched) != 1 || r.Missing[0] != "Kubernetes" {
		t.Fatalf("reply = %+v", r)
	}
	if u.in != 400 || u.out != 57 {
		t.Fatalf("usage = %+v", u)
	}
}

func TestGenerateDailyQuota(t *testing.T) {
	c, calls, slept := serve(t, step{429, dailyQuota})
	_, _, err := c.generate(context.Background(), []byte(`{"x":1}`))
	if !errors.Is(err, domain.ErrQuotaExhausted) {
		t.Fatalf("err = %v", err)
	}
	if *calls != 1 || len(*slept) != 0 {
		t.Fatalf("calls %d slept %v", *calls, *slept)
	}
}

func TestGenerateMinuteQuotaRetriesOnce(t *testing.T) {
	c, calls, slept := serve(t, step{429, minuteQuota}, step{200, okReply})
	if _, _, err := c.generate(context.Background(), []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	if *calls != 2 || len(*slept) != 1 || (*slept)[0] != 31*time.Second {
		t.Fatalf("calls %d slept %v", *calls, *slept)
	}
}

func TestGenerateMinuteQuotaTwiceFails(t *testing.T) {
	c, calls, _ := serve(t, step{429, `{}`}, step{429, minuteQuota})
	_, _, err := c.generate(context.Background(), []byte(`{"x":1}`))
	if err == nil || errors.Is(err, domain.ErrQuotaExhausted) {
		t.Fatalf("err = %v", err)
	}
	if *calls != 2 {
		t.Fatalf("calls %d", *calls)
	}
}

func TestGenerateMinuteQuotaDefaultDelay(t *testing.T) {
	c, _, slept := serve(t, step{429, `not json`}, step{200, okReply})
	if _, _, err := c.generate(context.Background(), []byte(`{"x":1}`)); err != nil {
		t.Fatal(err)
	}
	if (*slept)[0] != defaultRetryDelay {
		t.Fatalf("slept %v", *slept)
	}
}

func TestGenerateBadRequest(t *testing.T) {
	c, _, _ := serve(t, step{400, `{"error":{"code":400,"message":"Invalid JSON payload"}}`})
	_, _, err := c.generate(context.Background(), []byte(`{"x":1}`))
	if err == nil || !strings.Contains(err.Error(), "400") || !strings.Contains(err.Error(), "Invalid JSON payload") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "test-key") {
		t.Fatal("error leaks the key")
	}
}

func TestGenerateBlocked(t *testing.T) {
	for name, body := range map[string]string{
		"prompt":    `{"promptFeedback":{"blockReason":"SAFETY"}}`,
		"candidate": `{"candidates":[{"content":{"parts":[]},"finishReason":"SAFETY"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _, _ := serve(t, step{200, body})
			_, _, err := c.generate(context.Background(), []byte(`{"x":1}`))
			if !errors.Is(err, ErrBlocked) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestGenerateMalformed(t *testing.T) {
	for name, body := range map[string]string{
		"envelope":      `{"candidates":`,
		"reply text":    `{"candidates":[{"content":{"parts":[{"text":"score: 70"}]},"finishReason":"STOP"}]}`,
		"no candidates": `{"candidates":[]}`,
		"truncated":     `{"candidates":[{"content":{"parts":[{"text":"{\"score\":"}]},"finishReason":"MAX_TOKENS"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			c, _, _ := serve(t, step{200, body})
			_, _, err := c.generate(context.Background(), []byte(`{"x":1}`))
			if err == nil || errors.Is(err, ErrBlocked) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestTimerSleepHonoursContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := timerSleep(ctx, time.Hour); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}
