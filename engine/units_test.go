package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"syscall"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine/clock"
)

func TestTransitions(t *testing.T) {
	allowed := map[[2]Status]bool{
		{StatusQueued, StatusProbing}: true, {StatusQueued, StatusPaused}: true, {StatusQueued, StatusCanceled}: true,
		{StatusProbing, StatusDownloading}: true, {StatusProbing, StatusFailed}: true,
		{StatusProbing, StatusPaused}: true, {StatusProbing, StatusCanceled}: true,
		{StatusDownloading, StatusCompleted}: true, {StatusDownloading, StatusFailed}: true,
		{StatusDownloading, StatusPaused}: true, {StatusDownloading, StatusCanceled}: true,
		{StatusPaused, StatusDownloading}: true, {StatusPaused, StatusQueued}: true, {StatusPaused, StatusCanceled}: true,
		{StatusFailed, StatusQueued}: true, {StatusFailed, StatusCanceled}: true,
	}
	for _, from := range AllStatuses {
		for _, to := range AllStatuses {
			err := checkTransition(from, to)
			if allowed[[2]Status{from, to}] != (err == nil) {
				t.Fatalf("%s -> %s: err %v", from, to, err)
			}
			if err != nil && !errors.Is(err, ErrInvalidTransition) {
				t.Fatalf("wrong error type %v", err)
			}
		}
	}
	if !StatusProbing.Running() || StatusPaused.Running() {
		t.Fatal("running check")
	}
}

func TestBackoffDuration(t *testing.T) {
	cases := []struct {
		attempt int
		random  float64
		want    time.Duration
	}{
		{0, 0.5, time.Second}, {1, 0.5, 2 * time.Second}, {2, 0.5, 4 * time.Second},
		{0, 0, 800 * time.Millisecond}, {0, 1, 1200 * time.Millisecond},
		{10, 0.5, 30 * time.Second}, {99, 1, 36 * time.Second}, {-3, 0.5, time.Second},
	}
	for _, tc := range cases {
		got := BackoffDuration(tc.attempt, func() float64 { return tc.random })
		if got != tc.want {
			t.Fatalf("attempt %d random %v: got %v want %v", tc.attempt, tc.random, got, tc.want)
		}
	}
}

func TestParseRetryAfter(t *testing.T) {
	now := time.Date(2026, 11, 14, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		value string
		want  time.Duration
		ok    bool
	}{
		{"7", 7 * time.Second, true},
		{"500", 120 * time.Second, true},
		{now.Add(30 * time.Second).Format(http.TimeFormat), 30 * time.Second, true},
		{now.Add(time.Hour).Format(http.TimeFormat), 120 * time.Second, true},
		{now.Add(-time.Hour).Format(http.TimeFormat), 0, true},
		{"-1", 0, false}, {"", 0, false}, {"soon", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseRetryAfter(tc.value, now)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("%q: got %v %v", tc.value, got, ok)
		}
	}
}

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{retryable(errors.New("x")), true},
		{httpStatusError(404), false},
		{context.Canceled, false},
		{fmt.Errorf("write: %w", syscall.ENOSPC), false},
		{errors.New("unexpected EOF"), true},
		{errors.New("connection reset by peer"), true},
		{errors.New("something else"), false},
	}
	for _, tc := range cases {
		if got := IsRetryable(tc.err); got != tc.want {
			t.Fatalf("%v: got %v", tc.err, got)
		}
	}
	for _, status := range []int{408, 429, 500, 502, 503, 504} {
		if !IsRetryableStatus(status) {
			t.Fatalf("%d should retry", status)
		}
	}
	if IsRetryableStatus(404) || IsRetryableStatus(501) {
		t.Fatal("non retryable status")
	}
}

func TestCodeOf(t *testing.T) {
	if CodeOf(nil) != CodeNone || CodeOf(httpStatusError(403)) != "http_403" {
		t.Fatal("http code")
	}
	if CodeOf(fmt.Errorf("x: %w", syscall.ENOSPC)) != CodeDiskFull {
		t.Fatal("disk full code")
	}
	if CodeOf(errors.New("x")) != CodeNetwork {
		t.Fatal("default code")
	}
	wrapped := retryable(httpStatusError(503))
	if CodeOf(wrapped) != "http_503" {
		t.Fatalf("wrapped code %s", CodeOf(wrapped))
	}
	e := newError(CodeSourceChanged, nil)
	if e.Error() != "source_changed" || newError(CodeNetwork, errors.New("boom")).Error() != "network: boom" {
		t.Fatal("error text")
	}
}

func TestSpeedMeterEMA(t *testing.T) {
	start := time.Unix(0, 0)
	m := NewSpeedMeter(start)
	m.Add(500_000, start.Add(100*time.Millisecond))
	if r := m.Rate(start.Add(400 * time.Millisecond)); r != 0 {
		t.Fatalf("rate before first window %v", r)
	}
	if r := m.Rate(start.Add(500 * time.Millisecond)); r != 1_000_000 {
		t.Fatalf("first sample %v", r)
	}
	m.Add(250_000, start.Add(600*time.Millisecond))
	got := m.Rate(start.Add(time.Second))
	want := 0.3*500_000 + 0.7*1_000_000
	if got != want {
		t.Fatalf("ema %v want %v", got, want)
	}
	m.Reset(start)
	if m.Rate(start) != 0 {
		t.Fatal("reset")
	}
}

func TestEstimateETA(t *testing.T) {
	if _, ok := EstimateETA(-1, 1e6); ok {
		t.Fatal("unknown size")
	}
	if _, ok := EstimateETA(1000, 1023); ok {
		t.Fatal("slow speed")
	}
	if d, ok := EstimateETA(0, 2000); !ok || d != 0 {
		t.Fatal("zero remaining")
	}
	if d, ok := EstimateETA(10_000, 2000); !ok || d != 5*time.Second {
		t.Fatalf("eta %v", d)
	}
}

func TestLimiterRateOverFakeTime(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	limiter := NewLimiter(fake, 2_000_000)
	var total int64
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		defer close(done)
		for limiter.Wait(ctx, 64<<10) == nil {
			total += 64 << 10
		}
	}()
	deadline := time.Unix(0, 0).Add(3 * time.Second)
	for fake.Now().Before(deadline) {
		if !fake.WaitForTimers(1, 5*time.Second) {
			t.Fatal("limiter never waited")
		}
		fake.AdvanceToNextTimer()
	}
	cancel()
	<-done
	if total < 5_400_000 || total > 6_600_000 {
		t.Fatalf("transferred %d bytes in 3s, want 6MB ±10%%", total)
	}
}

func TestLimiterUnlimitedAndLargeChunks(t *testing.T) {
	limiter := NewLimiter(clock.Real(), 0)
	if !limiter.Unlimited() {
		t.Fatal("expected unlimited")
	}
	if err := limiter.Wait(context.Background(), 10<<20); err != nil {
		t.Fatal(err)
	}
	limiter.SetRate(1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := limiter.Wait(ctx, 2*limiterBurst); err == nil {
		t.Fatal("expected cancellation")
	}
}

func TestHTTPClientDisablesHTTP2AndCompression(t *testing.T) {
	client := NewHTTPClient()
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("unexpected transport type")
	}
	if transport.TLSNextProto == nil || len(transport.TLSNextProto) != 0 {
		t.Fatal("HTTP/2 not disabled")
	}
	if !transport.DisableCompression || transport.ForceAttemptHTTP2 {
		t.Fatal("compression or http2 enabled")
	}
	if transport.MaxConnsPerHost < MaxConnectionsPerDownload*MaxConcurrentDownloads {
		t.Fatal("connection limit too low")
	}
	via := make([]*http.Request, 10)
	if limitRedirects(nil, via) == nil || limitRedirects(nil, via[:9]) != nil {
		t.Fatal("redirect limit")
	}
}

func TestFakeClockTimers(t *testing.T) {
	fake := clock.NewFake(time.Unix(0, 0))
	timer := fake.NewTimer(time.Second)
	immediate := fake.NewTimer(0)
	<-immediate.C()
	if !timer.Stop() || timer.Stop() {
		t.Fatal("stop semantics")
	}
	timer = fake.NewTimer(time.Second)
	fake.Advance(time.Second)
	<-timer.C()
	if fake.AdvanceToNextTimer() || fake.PendingTimers() != 0 || len(fake.Requested()) != 3 {
		t.Fatal("fake clock bookkeeping")
	}
	real := clock.Real()
	rt := real.NewTimer(time.Millisecond)
	<-rt.C()
	rt.Stop()
	if real.Now().IsZero() {
		t.Fatal("real clock")
	}
}

func TestWindowsDiskFullErrno(t *testing.T) {
	want := runtime.GOOS == "windows"
	if isDiskFull(syscall.Errno(112)) != want || isDiskFull(fmt.Errorf("x: %w", syscall.Errno(39))) != want {
		t.Fatal("windows disk full errno")
	}
	if isDiskFull(errors.New("x")) {
		t.Fatal("plain error")
	}
}
