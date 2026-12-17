package domain

import "errors"

var (
	ErrNotFound          = errors.New("not found")
	ErrQuotaExhausted    = errors.New("quota exhausted")
	ErrSourceUnavailable = errors.New("source unavailable")
	ErrMissingKey        = errors.New("missing key")
)
