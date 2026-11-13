package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

const readBufferSize = 256 * 1024

var (
	errStalled       = errors.New("read stalled longer than the read timeout")
	errShortBody     = errors.New("connection closed before the range was complete")
	errUnexpected200 = errors.New("server ignored the byte range")
)

type worker struct {
	d    *download
	id   int
	info *workerInfo
	buf  []byte
}

func (d *download) newWorker() *worker {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.nextWorker++
	info := &workerInfo{speed: NewSpeedMeter(d.env.clock.Now())}
	d.workers[d.nextWorker] = info
	return &worker{d: d, id: d.nextWorker, info: info, buf: make([]byte, readBufferSize)}
}

func (w *worker) remove() {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	delete(w.d.workers, w.id)
}

func (w *worker) run(ctx context.Context) error {
	defer w.remove()
	for {
		seg := w.claim()
		if seg == nil {
			return nil
		}
		if err := w.fill(ctx, seg); err != nil {
			w.release(seg)
			return err
		}
	}
}

func (w *worker) claim() *Segment {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	seg := w.d.segments.Claim(w.id)
	w.info.segment = seg
	return seg
}

func (w *worker) release(seg *Segment) {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	w.d.segments.Release(seg)
	w.info.segment = nil
	w.info.retryAt = time.Time{}
}

func (w *worker) fill(ctx context.Context, seg *Segment) error {
	attempt := 0
	for {
		progressed, err := w.fetch(ctx, seg)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !IsRetryable(err) {
			return err
		}
		if progressed {
			attempt = 0
		}
		w.d.recordError(err)
		if attempt >= w.d.env.currentLimits().RetryCount {
			return &exhaustedError{err: err}
		}
		if err := w.d.env.waitRetry(ctx, attempt, err, w.setRetryAt); err != nil {
			return err
		}
		w.setRetryAt(time.Time{})
		attempt++
	}
}

type exhaustedError struct{ err error }

func (e *exhaustedError) Error() string { return "retries exhausted: " + e.err.Error() }
func (e *exhaustedError) Unwrap() error { return e.err }

func (w *worker) setRetryAt(t time.Time) {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	w.info.retryAt = t
}

func (w *worker) setConnected(connected bool) {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	w.info.connected = connected
}

func (d *download) recordError(err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.lastErr = err
}

func (w *worker) fetch(ctx context.Context, seg *Segment) (bool, error) {
	w.d.mu.Lock()
	start, end := seg.Current, seg.End
	finalURL, headers, validator := w.d.finalURL, w.d.headers, w.d.validatorLocked()
	w.d.mu.Unlock()
	if start >= end {
		return false, nil
	}
	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := w.d.env.req.newRequest(reqCtx, finalURL, headers)
	if err != nil {
		return false, err
	}
	req.Header.Set("Range", "bytes="+strconv.FormatInt(start, 10)+"-"+strconv.FormatInt(end-1, 10))
	if validator != "" {
		req.Header.Set("If-Range", validator)
	}
	resp, err := w.d.env.req.client.Do(req)
	if err != nil {
		return false, classifyRequestError(ctx, err)
	}
	defer resp.Body.Close()
	if err := w.d.checkRangeResponse(resp, start, validator != ""); err != nil {
		return false, err
	}
	w.setConnected(true)
	defer w.setConnected(false)
	return w.copyBody(ctx, cancel, seg, resp.Body)
}

func (d *download) validatorLocked() string {
	if d.etag != "" {
		return d.etag
	}
	return d.lastModified
}

func (d *download) checkRangeResponse(resp *http.Response, start int64, sentIfRange bool) error {
	switch resp.StatusCode {
	case http.StatusPartialContent:
	case http.StatusOK:
		if sentIfRange {
			return newError(CodeSourceChanged, errors.New("server returned the full file for an If-Range request"))
		}
		return retryable(errUnexpected200)
	default:
		return statusError(resp, d.env.clock.Now())
	}
	gotStart, _, total, err := parseContentRange(resp.Header.Get("Content-Range"))
	if err != nil {
		return retryable(err)
	}
	if total >= 0 && total != d.size {
		return newError(CodeSourceChanged, fmt.Errorf("size changed from %d to %d", d.size, total))
	}
	if gotStart != start {
		return retryable(fmt.Errorf("%w: range starts at %d, expected %d", errMalformedContentRange, gotStart, start))
	}
	return nil
}

func (w *worker) copyBody(ctx context.Context, cancel context.CancelFunc, seg *Segment, body io.Reader) (bool, error) {
	watchdog := newStallWatchdog(w.d.env.currentLimits().ReadTimeout, cancel)
	defer watchdog.stop()
	progressed := false
	for {
		n, readErr := body.Read(w.buf)
		if n > 0 {
			watchdog.pause()
			done, err := w.writeChunk(ctx, seg, w.buf[:n])
			if err != nil {
				return progressed, err
			}
			progressed = true
			if done {
				return true, nil
			}
			watchdog.resume()
		}
		if readErr != nil {
			return progressed, w.classifyReadError(ctx, seg, readErr, watchdog.fired())
		}
	}
}

func (w *worker) classifyReadError(ctx context.Context, seg *Segment, err error, stalled bool) error {
	if stalled {
		return retryable(errStalled)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, io.EOF) {
		w.d.mu.Lock()
		done := seg.Done()
		w.d.mu.Unlock()
		if done {
			return nil
		}
		return retryable(errShortBody)
	}
	return retryable(fmt.Errorf("read body: %w", err))
}

func (w *worker) writeChunk(ctx context.Context, seg *Segment, chunk []byte) (bool, error) {
	if err := w.d.env.limiter.Wait(ctx, len(chunk)); err != nil {
		return false, err
	}
	w.d.mu.Lock()
	offset, granted := w.d.segments.Reserve(seg, int64(len(chunk)))
	file := w.d.file
	w.d.mu.Unlock()
	if granted == 0 {
		return true, nil
	}
	written, err := file.WriteAt(chunk[:granted], offset)
	w.d.mu.Lock()
	w.d.segments.Commit(seg, granted, int64(written))
	done := seg.Done()
	w.d.mu.Unlock()
	if err != nil {
		return false, classifyDiskError(fmt.Errorf("write part file: %w", err))
	}
	now := w.d.env.clock.Now()
	w.info.speed.Add(granted, now)
	w.d.speed.Add(granted, now)
	return done || granted < int64(len(chunk)), nil
}

type stallWatchdog struct {
	timeout time.Duration
	timer   *time.Timer
	hit     atomic.Bool
}

func newStallWatchdog(timeout time.Duration, cancel context.CancelFunc) *stallWatchdog {
	w := &stallWatchdog{timeout: timeout}
	w.timer = time.AfterFunc(timeout, func() {
		w.hit.Store(true)
		cancel()
	})
	return w
}

func (w *stallWatchdog) pause()      { w.timer.Stop() }
func (w *stallWatchdog) resume()     { w.timer.Reset(w.timeout) }
func (w *stallWatchdog) stop()       { w.timer.Stop() }
func (w *stallWatchdog) fired() bool { return w.hit.Load() }
