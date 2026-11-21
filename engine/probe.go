package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/regnoz202/tradio/engine/clock"
)

type ProbeResult struct {
	FinalURL     string
	Size         int64
	AcceptRanges bool
	ETag         string
	LastModified string
	FileName     string
	ContentType  string
}

type requester struct {
	client    *http.Client
	userAgent string
	clock     clock.Clock
}

func (r requester) newRequest(ctx context.Context, rawURL string, headers http.Header) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, newError(CodeInvalidURL, fmt.Errorf("build request: %w", err))
	}
	for key, values := range headers {
		for _, v := range values {
			req.Header.Add(key, v)
		}
	}
	if req.Header.Get("User-Agent") == "" && r.userAgent != "" {
		req.Header.Set("User-Agent", r.userAgent)
	}
	req.Header.Set("Accept-Encoding", "identity")
	return req, nil
}

func (r requester) probeOnce(ctx context.Context, rawURL string, headers http.Header, withRange bool) (ProbeResult, error) {
	req, err := r.newRequest(ctx, rawURL, headers)
	if err != nil {
		return ProbeResult{}, err
	}
	if withRange {
		req.Header.Set("Range", "bytes=0-0")
	}
	resp, err := r.client.Do(req)
	if err != nil {
		return ProbeResult{}, classifyRequestError(ctx, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusPartialContent:
		_, _ = io.CopyN(io.Discard, resp.Body, 1)
		return probeFromPartial(resp)
	case resp.StatusCode == http.StatusOK:
		return probeFromFull(resp), nil
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && withRange:
		return r.probeOnce(ctx, rawURL, headers, false)
	default:
		return ProbeResult{}, statusError(resp, r.clock.Now())
	}
}

func classifyRequestError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) && strings.Contains(urlErr.Err.Error(), "redirects") {
		return newError(CodeNetwork, fmt.Errorf("follow redirects: %w", err))
	}
	return retryable(fmt.Errorf("send request: %w", err))
}

func statusError(resp *http.Response, now time.Time) error {
	err := httpStatusError(resp.StatusCode)
	if !IsRetryableStatus(resp.StatusCode) {
		return err
	}
	if delay, ok := ParseRetryAfter(resp.Header.Get("Retry-After"), now); ok {
		return retryableWithDelay(err, delay)
	}
	return retryable(err)
}

func probeFromPartial(resp *http.Response) (ProbeResult, error) {
	result := baseProbeResult(resp)
	_, _, total, err := parseContentRange(resp.Header.Get("Content-Range"))
	if err != nil {
		return ProbeResult{}, retryable(err)
	}
	result.Size = total
	result.AcceptRanges = total > 0
	return result, nil
}

func probeFromFull(resp *http.Response) ProbeResult {
	result := baseProbeResult(resp)
	result.Size = resp.ContentLength
	return result
}

func baseProbeResult(resp *http.Response) ProbeResult {
	finalURL := resp.Request.URL
	return ProbeResult{
		FinalURL:     finalURL.String(),
		Size:         -1,
		ETag:         strongETag(resp.Header.Get("ETag")),
		LastModified: resp.Header.Get("Last-Modified"),
		ContentType:  resp.Header.Get("Content-Type"),
		FileName:     ResolveFileName(resp.Header.Get("Content-Disposition"), finalURL, resp.Header.Get("Content-Type")),
	}
}

func strongETag(etag string) string {
	etag = strings.TrimSpace(etag)
	if strings.HasPrefix(etag, "W/") || !strings.HasPrefix(etag, `"`) {
		return ""
	}
	return etag
}

var errMalformedContentRange = errors.New("malformed Content-Range")

func parseContentRange(value string) (start, end, total int64, err error) {
	spec, found := strings.CutPrefix(strings.TrimSpace(value), "bytes ")
	if !found {
		return 0, 0, 0, fmt.Errorf("%w: %q", errMalformedContentRange, value)
	}
	rangePart, totalPart, found := strings.Cut(spec, "/")
	if !found {
		return 0, 0, 0, fmt.Errorf("%w: %q", errMalformedContentRange, value)
	}
	first, last, found := strings.Cut(rangePart, "-")
	if !found {
		return 0, 0, 0, fmt.Errorf("%w: %q", errMalformedContentRange, value)
	}
	start, err1 := strconv.ParseInt(first, 10, 64)
	end, err2 := strconv.ParseInt(last, 10, 64)
	if err1 != nil || err2 != nil || start < 0 || end < start {
		return 0, 0, 0, fmt.Errorf("%w: %q", errMalformedContentRange, value)
	}
	total = -1
	if totalPart != "*" {
		parsed, err := strconv.ParseInt(totalPart, 10, 64)
		if err != nil || parsed <= end {
			return 0, 0, 0, fmt.Errorf("%w: %q", errMalformedContentRange, value)
		}
		total = parsed
	}
	return start, end, total, nil
}
