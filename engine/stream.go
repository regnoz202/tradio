package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

func (w *worker) runStream(ctx context.Context) error {
	defer w.remove()
	attempt := 0
	for {
		err := w.streamOnce(ctx)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !IsRetryable(err) {
			return err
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

func (w *worker) streamOnce(ctx context.Context) error {
	w.d.mu.Lock()
	w.d.streamed = 0
	rawURL, headers := w.d.finalURL, w.d.headers
	w.d.mu.Unlock()
	reqCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := w.d.env.req.newRequest(reqCtx, rawURL, headers)
	if err != nil {
		return err
	}
	resp, err := w.d.env.req.client.Do(req)
	if err != nil {
		return classifyRequestError(ctx, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp, w.d.env.clock.Now())
	}
	w.d.mu.Lock()
	if resp.ContentLength >= 0 {
		w.d.size = resp.ContentLength
	}
	w.d.mu.Unlock()
	w.setConnected(true)
	defer w.setConnected(false)
	return w.copyStream(ctx, cancel, resp.Body)
}

func (w *worker) copyStream(ctx context.Context, cancel context.CancelFunc, body io.Reader) error {
	watchdog := newStallWatchdog(w.d.env.currentLimits().ReadTimeout, cancel)
	defer watchdog.stop()
	for {
		n, readErr := body.Read(w.buf)
		if n > 0 {
			watchdog.pause()
			if err := w.writeStreamChunk(ctx, w.buf[:n]); err != nil {
				return err
			}
			watchdog.resume()
		}
		if readErr == nil {
			continue
		}
		if watchdog.fired() {
			return retryable(errStalled)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(readErr, io.EOF) {
			return w.finishStream()
		}
		return retryable(fmt.Errorf("read body: %w", readErr))
	}
}

func (w *worker) writeStreamChunk(ctx context.Context, chunk []byte) error {
	if err := w.d.env.limiter.Wait(ctx, len(chunk)); err != nil {
		return err
	}
	w.d.mu.Lock()
	offset, size, file := w.d.streamed, w.d.size, w.d.file
	w.d.mu.Unlock()
	if size >= 0 {
		chunk = chunk[:max(0, min(int64(len(chunk)), size-offset))]
	}
	if len(chunk) == 0 {
		return nil
	}
	written, err := file.WriteAt(chunk, offset)
	w.d.mu.Lock()
	w.d.streamed += int64(written)
	w.d.mu.Unlock()
	if err != nil {
		return classifyDiskError(fmt.Errorf("write part file: %w", err))
	}
	now := w.d.env.clock.Now()
	w.info.speed.Add(int64(written), now)
	w.d.speed.Add(int64(written), now)
	return nil
}

func (w *worker) finishStream() error {
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	if w.d.size >= 0 && w.d.streamed < w.d.size {
		return retryable(errShortBody)
	}
	w.d.size = w.d.streamed
	w.d.streamDone = true
	return nil
}
