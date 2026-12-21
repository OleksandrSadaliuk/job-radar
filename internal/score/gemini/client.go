package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	defaultBaseURL    = "https://generativelanguage.googleapis.com/v1beta"
	defaultRetryDelay = 60 * time.Second
	maxBodyBytes      = 1 << 20
	maxMessageRunes   = 300
)

var ErrBlocked = errors.New("gemini: reply blocked")

type client struct {
	key     string
	model   string
	baseURL string
	http    *http.Client
	sleep   func(context.Context, time.Duration) error
}

type usage struct {
	in  int
	out int
}

type reply struct {
	Score   int      `json:"score"`
	Verdict string   `json:"verdict"`
	Reasons []string `json:"reasons"`
	Matched []string `json:"matched"`
	Missing []string `json:"missing"`
}

type response struct {
	Candidates []struct {
		Content      content `json:"content"`
		FinishReason string  `json:"finishReason"`
	} `json:"candidates"`
	PromptFeedback struct {
		BlockReason string `json:"blockReason"`
	} `json:"promptFeedback"`
	UsageMetadata struct {
		PromptTokenCount     int `json:"promptTokenCount"`
		CandidatesTokenCount int `json:"candidatesTokenCount"`
		ThoughtsTokenCount   int `json:"thoughtsTokenCount"`
	} `json:"usageMetadata"`
}

type apiError struct {
	Error struct {
		Message string `json:"message"`
		Details []struct {
			Violations []struct {
				QuotaID string `json:"quotaId"`
			} `json:"violations"`
			RetryDelay string `json:"retryDelay"`
		} `json:"details"`
	} `json:"error"`
}

func (c *client) generate(ctx context.Context, body []byte) (reply, usage, error) {
	for attempt := 0; ; attempt++ {
		status, raw, err := c.post(ctx, body)
		if err != nil {
			return reply{}, usage{}, err
		}
		if status == http.StatusOK {
			return parseResponse(raw)
		}
		var ae apiError
		_ = json.Unmarshal(raw, &ae)
		if status == http.StatusTooManyRequests {
			if ae.perDay() {
				return reply{}, usage{}, fmt.Errorf("gemini: daily quota: %w", domain.ErrQuotaExhausted)
			}
			if attempt == 0 {
				if err := c.sleep(ctx, ae.retryDelay()); err != nil {
					return reply{}, usage{}, err
				}
				continue
			}
		}
		return reply{}, usage{}, fmt.Errorf("gemini: status %d: %s", status, capRunes(ae.Error.Message, maxMessageRunes))
	}
}

func (c *client) post(ctx context.Context, body []byte) (int, []byte, error) {
	endpoint := c.baseURL + "/models/" + url.PathEscape(c.model) + ":generateContent"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("gemini: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("gemini: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return 0, nil, fmt.Errorf("gemini: read body: %w", err)
	}
	return resp.StatusCode, raw, nil
}

func parseResponse(raw []byte) (reply, usage, error) {
	var r response
	if err := json.Unmarshal(raw, &r); err != nil {
		return reply{}, usage{}, fmt.Errorf("gemini: malformed response: %w", err)
	}
	u := usage{in: r.UsageMetadata.PromptTokenCount, out: r.UsageMetadata.CandidatesTokenCount + r.UsageMetadata.ThoughtsTokenCount}
	if r.PromptFeedback.BlockReason != "" {
		return reply{}, u, fmt.Errorf("%w: %s", ErrBlocked, r.PromptFeedback.BlockReason)
	}
	if len(r.Candidates) == 0 {
		return reply{}, u, errors.New("gemini: no candidates")
	}
	cand := r.Candidates[0]
	switch cand.FinishReason {
	case "STOP", "":
	case "MAX_TOKENS":
		return reply{}, u, errors.New("gemini: reply truncated at max tokens")
	default:
		return reply{}, u, fmt.Errorf("%w: %s", ErrBlocked, cand.FinishReason)
	}
	var text strings.Builder
	for _, p := range cand.Content.Parts {
		text.WriteString(p.Text)
	}
	var out reply
	if err := json.Unmarshal([]byte(text.String()), &out); err != nil {
		return reply{}, u, fmt.Errorf("gemini: malformed reply: %w", err)
	}
	return out, u, nil
}

func (e apiError) perDay() bool {
	for _, d := range e.Error.Details {
		for _, v := range d.Violations {
			if strings.Contains(v.QuotaID, "PerDay") {
				return true
			}
		}
	}
	return false
}

func (e apiError) retryDelay() time.Duration {
	for _, d := range e.Error.Details {
		if d.RetryDelay == "" {
			continue
		}
		if delay, err := time.ParseDuration(d.RetryDelay); err == nil && delay > 0 {
			return delay
		}
	}
	return defaultRetryDelay
}

func timerSleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
