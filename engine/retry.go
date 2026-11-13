package engine

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	baseBackoff       = time.Second
	maxBackoff        = 30 * time.Second
	maxRetryAfter     = 120 * time.Second
	backoffJitter     = 0.2
	maxBackoffAttempt = 16
)

func BackoffDuration(attempt int, random func() float64) time.Duration {
	attempt = max(0, min(attempt, maxBackoffAttempt))
	delay := min(maxBackoff, baseBackoff<<attempt)
	factor := 1 + backoffJitter*(2*random()-1)
	return time.Duration(float64(delay) * factor)
}

func ParseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 {
			return 0, false
		}
		return min(time.Duration(seconds)*time.Second, maxRetryAfter), true
	}
	when, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	return max(0, min(when.Sub(now), maxRetryAfter)), true
}

func IsRetryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway,
		http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

type retryableError struct {
	err        error
	retryAfter time.Duration
	hasDelay   bool
}

func (e *retryableError) Error() string { return e.err.Error() }
func (e *retryableError) Unwrap() error { return e.err }

func retryable(err error) error {
	return &retryableError{err: err}
}

func retryableWithDelay(err error, delay time.Duration) error {
	return &retryableError{err: err, retryAfter: delay, hasDelay: true}
}

func IsRetryable(err error) bool {
	if err == nil {
		return false
	}
	var r *retryableError
	if errors.As(err, &r) {
		return true
	}
	var e *Error
	if errors.As(err, &e) {
		return false
	}
	if errors.Is(err, context.Canceled) || isDiskFull(err) || isPermissionError(err) {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return isTransportError(err)
}

func isTransportError(err error) bool {
	msg := err.Error()
	for _, marker := range []string{"EOF", "connection reset", "broken pipe", "connection refused", "timeout", "stalled"} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}

func retryDelay(err error) (time.Duration, bool) {
	var r *retryableError
	if errors.As(err, &r) && r.hasDelay {
		return r.retryAfter, true
	}
	return 0, false
}
