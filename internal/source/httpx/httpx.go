package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

const (
	repoURL      = "https://github.com/OleksandrSadaliuk/job-radar"
	drainLimit   = 64 << 10
	defaultTries = 3
)

type Option func(*Client)

type Client struct {
	http      *http.Client
	userAgent string
	tries     int
	baseDelay time.Duration
	maxDelay  time.Duration
	maxBody   int64
	sleep     func(ctx context.Context, d time.Duration) error
}

func New(version string, opts ...Option) *Client {
	c := &Client{
		http:      &http.Client{Timeout: 20 * time.Second},
		userAgent: "JobRadar/" + version + " (+" + repoURL + ")",
		tries:     defaultTries,
		baseDelay: time.Second,
		maxDelay:  30 * time.Second,
		maxBody:   10 << 20,
		sleep:     timerSleep,
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.http = h }
}

func WithSleep(f func(ctx context.Context, d time.Duration) error) Option {
	return func(c *Client) { c.sleep = f }
}

func NoSleep(ctx context.Context, _ time.Duration) error {
	return ctx.Err()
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

type StatusError struct {
	Host string
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("%s: status %d: %s", e.Host, e.Code, domain.ErrSourceUnavailable)
}

func (e *StatusError) Unwrap() error {
	return domain.ErrSourceUnavailable
}

func (c *Client) GetJSON(ctx context.Context, rawURL string, out any) error {
	return c.do(ctx, http.MethodGet, rawURL, nil, out)
}

func (c *Client) PostJSON(ctx context.Context, rawURL string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	return c.do(ctx, http.MethodPost, rawURL, payload, out)
}

func hostOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "invalid-url"
	}
	return u.Host
}

func (c *Client) do(ctx context.Context, method, rawURL string, payload []byte, out any) error {
	host := hostOf(rawURL)
	var last error
	for attempt := 0; attempt < c.tries; attempt++ {
		wait, err := c.once(ctx, method, rawURL, host, payload, out, attempt)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		last = err
		if wait < 0 || attempt == c.tries-1 {
			break
		}
		if serr := c.sleep(ctx, wait); serr != nil {
			return serr
		}
	}
	return last
}

func (c *Client) once(ctx context.Context, method, rawURL, host string, payload []byte, out any, attempt int) (time.Duration, error) {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return -1, fmt.Errorf("%s %s: invalid request: %w", method, host, domain.ErrSourceUnavailable)
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return -1, ctx.Err()
		}
		cause := err
		var ue *url.Error
		if errors.As(err, &ue) {
			cause = ue.Err
		}
		return c.backoff(attempt), fmt.Errorf("%s %s: %v: %w", method, host, cause, domain.ErrSourceUnavailable)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, drainLimit))
		_ = resp.Body.Close()
	}()
	switch {
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		serr := &StatusError{Host: host, Code: resp.StatusCode}
		wait := c.backoff(attempt)
		if h := resp.Header.Get("Retry-After"); h != "" {
			if d, ok := parseRetryAfter(h); ok {
				if d > c.maxDelay {
					return -1, serr
				}
				wait = d
			}
		}
		return wait, serr
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return -1, &StatusError{Host: host, Code: resp.StatusCode}
	}
	if out == nil {
		return 0, nil
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, c.maxBody)).Decode(out); err != nil {
		if ctx.Err() != nil {
			return -1, ctx.Err()
		}
		return -1, fmt.Errorf("decode %s: %w: %v", host, domain.ErrSourceUnavailable, err)
	}
	return 0, nil
}

func (c *Client) backoff(attempt int) time.Duration {
	d := c.baseDelay << attempt
	if d <= 0 || d > c.maxDelay {
		return c.maxDelay
	}
	return d
}

func parseRetryAfter(h string) (time.Duration, bool) {
	if n, err := strconv.Atoi(h); err == nil {
		if n < 0 {
			return 0, false
		}
		return time.Duration(n) * time.Second, true
	}
	if t, err := http.ParseTime(h); err == nil {
		return max(time.Until(t), 0), true
	}
	return 0, false
}
