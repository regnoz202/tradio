package engine

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/goleak"

	"github.com/regnoz202/tradio/engine/clock"
	"github.com/regnoz202/tradio/engine/testutil"
)

func TestRetryBackoffDurations(t *testing.T) {
	opts := rangedOptions(2<<20, 30)
	opts.FailFirstN = 3
	srv := testutil.NewServer(t, opts)
	var fake *clock.Fake
	h := newHarness(t, autoAdvanceClock(t), func(c *Config) { fake = c.Clock.(*clock.Fake) })
	id := h.add(srv.FileURL(), 2)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second}
	got := fake.Requested()
	if len(got) != len(want) {
		t.Fatalf("waits %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("waits %v, want %v", got, want)
		}
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestBackoffJitterBounds(t *testing.T) {
	for _, r := range []float64{0, 0.25, 0.75, 0.999} {
		d := BackoffDuration(2, func() float64 { return r })
		if d < 3200*time.Millisecond || d > 4800*time.Millisecond {
			t.Fatalf("jitter out of bounds: %v", d)
		}
	}
}

func TestRetryAfterIsHonoured(t *testing.T) {
	start := time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name, header string
		want         time.Duration
	}{
		{"seconds", "7", 7 * time.Second},
		{"http date", start.Add(45 * time.Second).Format(http.TimeFormat), 45 * time.Second},
		{"capped", "1000", 120 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := rangedOptions(1<<20, 31)
			opts.FailFirstN, opts.FailStatus, opts.RetryAfter = 1, http.StatusTooManyRequests, tc.header
			srv := testutil.NewServer(t, opts)
			var fake *clock.Fake
			h := newHarness(t, autoAdvanceClock(t), func(c *Config) { fake = c.Clock.(*clock.Fake) })
			id := h.add(srv.FileURL(), 1)
			waitStatus(t, h.m, id, StatusCompleted)
			if got := fake.Requested(); len(got) != 1 || got[0] != tc.want {
				t.Fatalf("waits %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRetriesExhaustedFailsDownload(t *testing.T) {
	opts := rangedOptions(1<<20, 32)
	opts.FailFirstN = 100
	srv := testutil.NewServer(t, opts)
	h := newHarness(t, autoAdvanceClock(t), func(c *Config) { c.Limits.RetryCount = 2 })
	id := h.add(srv.FileURL(), 1)
	snap := waitStatus(t, h.m, id, StatusFailed)
	if snap.ErrorCode != "http_503" || len(srv.Requests()) != 3 {
		t.Fatalf("code %s requests %d", snap.ErrorCode, len(srv.Requests()))
	}
}

func TestExhaustedWorkerSegmentFinishedByOthers(t *testing.T) {
	opts := rangedOptions(16<<20, 33)
	opts.DropAfterBytes, opts.DropCount = 300<<10, 1
	opts.PerConnectionBytesPerSec = 8 << 20
	srv := testutil.NewServer(t, opts)
	h := newHarness(t, func(c *Config) { c.Limits.RetryCount = 0 })
	id := h.add(srv.FileURL(), 4)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestStalledReadIsRetried(t *testing.T) {
	opts := rangedOptions(2<<20, 34)
	opts.StallCount, opts.StallAfterBytes, opts.StallFor = 1, 100<<10, 3*time.Second
	srv := testutil.NewServer(t, opts)
	h := newHarness(t, autoAdvanceClock(t), func(c *Config) { c.Limits.ReadTimeout = 150 * time.Millisecond })
	id := h.add(srv.FileURL(), 1)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	if srv.RequestCount() < 3 {
		t.Fatalf("expected a retry, got %d requests", srv.RequestCount())
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func slowServer(t *testing.T, seed uint64) *testutil.Server {
	opts := rangedOptions(8<<20, seed)
	opts.PerConnectionBytesPerSec = 256 << 10
	return testutil.NewServer(t, opts)
}

func countStatus(m *Manager, status Status) int {
	n := 0
	for _, s := range m.List() {
		if s.Status == status {
			n++
		}
	}
	return n
}

func runningCount(m *Manager) int {
	return countStatus(m, StatusProbing) + countStatus(m, StatusDownloading)
}

func TestQueueRespectsConcurrencyLimit(t *testing.T) {
	srv := slowServer(t, 40)
	h := newHarness(t, func(c *Config) { c.Limits.MaxConcurrentDownloads = 2 })
	var ids []DownloadID
	for i := 0; i < 5; i++ {
		ids = append(ids, h.add(srv.FileURL(), 1))
		time.Sleep(time.Millisecond)
	}
	if running := runningCount(h.m); running != 2 {
		t.Fatalf("%d running", running)
	}
	if err := h.m.Pause(ids[0]); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, h.m, ids[2], StatusProbing, StatusDownloading)
	if s, _ := h.m.Get(ids[3]); s.Status != StatusQueued {
		t.Fatalf("fourth download %s", s.Status)
	}
	if err := h.m.Start(ids[4]); err != nil {
		t.Fatal(err)
	}
	if running := runningCount(h.m); running != 3 {
		t.Fatalf("start now: %d running", running)
	}
	if err := h.m.Resume(ids[0]); err != nil {
		t.Fatal(err)
	}
	if s, _ := h.m.Get(ids[0]); s.Status != StatusQueued {
		t.Fatalf("resume beyond limit should queue, got %s", s.Status)
	}
}

func TestPauseAllAndResumeAll(t *testing.T) {
	srv := slowServer(t, 41)
	h := newHarness(t, func(c *Config) { c.Limits.MaxConcurrentDownloads = 1 })
	a, b := h.add(srv.FileURL(), 1), h.add(srv.FileURL(), 1)
	_ = h.m.PauseAll()
	if countStatus(h.m, StatusPaused) != 2 {
		t.Fatal("pause all")
	}
	_ = h.m.ResumeAll()
	waitStatus(t, h.m, a, StatusProbing, StatusDownloading)
	if s, _ := h.m.Get(b); s.Status != StatusQueued {
		t.Fatalf("second should be queued, got %s", s.Status)
	}
}

func TestInvalidActionsAreRejected(t *testing.T) {
	srv := slowServer(t, 42)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 1)
	if err := h.m.Resume(id); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("resume running: %v", err)
	}
	if err := h.m.Retry(id); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("retry running: %v", err)
	}
	if err := h.m.RestartFromZero(id); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("restart running: %v", err)
	}
	if err := h.m.Pause("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	for _, fn := range []func(DownloadID) error{h.m.Start, h.m.Resume, h.m.Retry, h.m.RestartFromZero} {
		if err := fn("missing"); !errors.Is(err, ErrNotFound) {
			t.Fatalf("missing: %v", err)
		}
	}
	if err := h.m.Cancel("missing", false); !errors.Is(err, ErrNotFound) {
		t.Fatal("cancel missing")
	}
	if _, ok := h.m.Get("missing"); ok {
		t.Fatal("get missing")
	}
}

func TestCancelDeletesPartFileAndStateQuickly(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	srv := slowServer(t, 43)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	waitProgress(t, h.m, id, 64<<10)
	snap, _ := h.m.Get(id)
	partPath := filepath.Join(snap.Directory, snap.FileName+PartFileSuffix)
	started := time.Now()
	if err := h.m.Cancel(id, true); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("cancel took %v", elapsed)
	}
	if _, err := os.Stat(partPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("part file still exists")
	}
	if _, ok := h.store.get(id); ok {
		t.Fatal("state still exists")
	}
	if _, ok := h.m.Get(id); ok {
		t.Fatal("download still listed")
	}
	_ = h.m.Shutdown(context.Background())
	srv.Close()
	srv.Client().CloseIdleConnections()
	h.m.env.req.client.CloseIdleConnections()
}

func TestRemoveCompletedKeepsOrDeletesFile(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(1000, 44))
	h := newHarness(t)
	keep := h.add(srv.FileURL(), 1)
	gone := h.add(srv.FileURL(), 1)
	k := waitStatus(t, h.m, keep, StatusCompleted)
	g := waitStatus(t, h.m, gone, StatusCompleted)
	if err := h.m.Cancel(keep, false); err != nil {
		t.Fatal(err)
	}
	if err := h.m.Cancel(gone, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(k.Directory, k.FileName)); err != nil {
		t.Fatal("kept file removed")
	}
	if _, err := os.Stat(filepath.Join(g.Directory, g.FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("file not deleted")
	}
	if hist, _ := h.store.Load(); len(hist) != 0 {
		t.Fatalf("history %d", len(hist))
	}
}

func TestHistoryAndStatusesRestoredOnStart(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(1000, 45))
	h := newHarness(t)
	done := h.add(srv.FileURL(), 1)
	waitStatus(t, h.m, done, StatusCompleted)
	h.store.saved["running"] = SavedDownload{Version: 1, ID: "running", URL: srv.FileURL(), Status: StatusDownloading, Size: -1, Directory: h.dir, AddedAt: time.Now()}
	h.store.saved["weird"] = SavedDownload{Version: 1, ID: "weird", URL: srv.FileURL(), Status: StatusCompleted, Size: -1, Directory: h.dir}
	_ = h.m.Shutdown(context.Background())
	m := h.newManager()
	if s, _ := m.Get(done); s.Status != StatusCompleted || s.Downloaded != 1000 {
		t.Fatalf("history %+v", s)
	}
	if s, _ := m.Get("running"); s.Status != StatusPaused {
		t.Fatalf("running restored as %s", s.Status)
	}
	if s, _ := m.Get("weird"); s.Status != StatusPaused {
		t.Fatalf("unexpected status restored as %s", s.Status)
	}
}

func TestShutdownPersistsRunningDownloads(t *testing.T) {
	srv := slowServer(t, 46)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 2)
	waitProgress(t, h.m, id, 64<<10)
	if err := h.m.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
	saved, ok := h.store.get(id)
	if !ok || saved.Status != StatusDownloading || len(saved.Segments) == 0 {
		t.Fatalf("saved %+v", saved)
	}
	if _, err := h.m.Add(context.Background(), AddRequest{URL: srv.FileURL(), Directory: h.dir}); !errors.Is(err, ErrShutdown) {
		t.Fatalf("add after shutdown: %v", err)
	}
	if err := h.m.Shutdown(context.Background()); err != nil {
		t.Fatal("second shutdown")
	}
}

func TestEventsAreDelivered(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(2<<20, 47))
	h := newHarness(t)
	events, unsubscribe := h.m.Subscribe()
	defer unsubscribe()
	id := h.add(srv.FileURL(), 2)
	seen := map[EventKind]bool{}
	timeout := time.After(30 * time.Second)
	for !seen[EventCompleted] {
		select {
		case e := <-events:
			seen[e.Kind] = true
			if e.Kind == EventCompleted && e.ID != id {
				t.Fatal("wrong id")
			}
		case <-timeout:
			t.Fatalf("events seen %v", seen)
		}
	}
	if !seen[EventAdded] || !seen[EventStatusChanged] {
		t.Fatalf("events seen %v", seen)
	}
	_ = h.m.Cancel(id, false)
	for e := range events {
		if e.Kind == EventRemoved {
			break
		}
	}
}

func TestUpdateLimitsAppliesSpeedLimit(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(4<<20, 48))
	h := newHarness(t)
	h.m.UpdateLimits(Limits{MaxConnections: 4, MaxConcurrentDownloads: 3, SpeedLimitBytesPerSec: 2 << 20, RetryCount: 5, ReadTimeout: time.Second})
	started := time.Now()
	id := h.add(srv.FileURL(), 4)
	waitStatus(t, h.m, id, StatusCompleted)
	if elapsed := time.Since(started); elapsed < 1500*time.Millisecond {
		t.Fatalf("4 MiB at 2 MiB/s finished in %v", elapsed)
	}
}

func TestLimitsNormalized(t *testing.T) {
	l := Limits{MaxConnections: 99, MaxConcurrentDownloads: 0, RetryCount: -1, SpeedLimitBytesPerSec: -5}.normalized()
	if l.MaxConnections != 32 || l.MaxConcurrentDownloads != 1 || l.RetryCount != 0 || l.ReadTimeout != 30*time.Second || l.SpeedLimitBytesPerSec != 0 {
		t.Fatalf("normalized %+v", l)
	}
}

func TestNonResumableDownloadRestartsFromZero(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 4 << 20, Seed: 49, SendContentLength: true, PerConnectionBytesPerSec: 2 << 20})
	h := newHarness(t)
	id := h.add(srv.FileURL(), 8)
	waitProgress(t, h.m, id, 512<<10)
	_ = h.m.Pause(id)
	waitStatus(t, h.m, id, StatusPaused)
	_ = h.m.Resume(id)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestSnapshotDetails(t *testing.T) {
	srv := slowServer(t, 50)
	h := newHarness(t)
	id := h.add(srv.FileURL()+"?token=secret", 4)
	waitProgress(t, h.m, id, 256<<10)
	time.Sleep(600 * time.Millisecond)
	snap, _ := h.m.Get(id)
	if snap.DisplayURL == "" || snap.Protocol != "HTTP/1.1" || !snap.Resumable || snap.Category != CategoryOther {
		t.Fatalf("snapshot %+v", snap)
	}
	if snap.Speed <= 0 || len(snap.Segments) < 2 || snap.ActiveConnections == 0 {
		t.Fatalf("live details %+v", snap)
	}
	states := map[SegmentState]bool{}
	for _, s := range snap.Segments {
		states[s.State] = true
	}
	if !states[SegmentActive] {
		t.Fatalf("segment states %v", states)
	}
	if displayURL("https://h.test/a%20b?x=1") != "h.test/a%20b" || displayURL("::") != "" {
		t.Fatal("display url")
	}
	if protocolOf("https://x") != "HTTPS (HTTP/1.1)" || protocolOf("") != "" {
		t.Fatal("protocol")
	}
}

func TestRetryFailedDownload(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 3 << 20, Seed: 51, SupportsRanges: true, FailFirstN: 1, FailStatus: http.StatusNotFound})
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	if snap := waitStatus(t, h.m, id, StatusFailed); snap.ErrorCode != "http_404" {
		t.Fatalf("code %s", snap.ErrorCode)
	}
	if err := h.m.Retry(id); err != nil {
		t.Fatal(err)
	}
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted || snap.ErrorCode != CodeNone {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestStreamDownloadRetriesAfterDrop(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 2<<20 + 3, Seed: 52, SendContentLength: true, DropAfterBytes: 300 << 10, DropCount: 2})
	h := newHarness(t, autoAdvanceClock(t))
	id := h.add(srv.FileURL(), 4)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestStreamDownloadGivesUp(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 1 << 20, Seed: 53, SendContentLength: true, DropAfterBytes: 1000, DropCount: 10})
	h := newHarness(t, autoAdvanceClock(t), func(c *Config) { c.Limits.RetryCount = 1 })
	id := h.add(srv.FileURL(), 1)
	snap := waitStatus(t, h.m, id, StatusFailed)
	if snap.ErrorCode != CodeNetwork {
		t.Fatalf("code %s", snap.ErrorCode)
	}
	var exhausted *exhaustedError
	err := error(&exhaustedError{err: errShortBody})
	if !errors.As(err, &exhausted) || errors.Unwrap(err) != errShortBody || err.Error() == "" {
		t.Fatal("exhausted error wrapping")
	}
}

func TestHistoryWithoutSegmentsIsRestored(t *testing.T) {
	h := newHarness(t)
	h.store.history = append(h.store.history, SavedDownload{
		Version: 1, ID: "done", URL: "https://x.test/a.zip", FileName: "a.zip", Directory: h.dir,
		Size: 10 << 20, AcceptRanges: true, Prepared: true, Status: StatusCompleted,
		CompletedAt: time.Now(), AddedAt: time.Now(),
	})
	m := h.newManager()
	snap, ok := m.Get("done")
	if !ok || snap.Status != StatusCompleted || snap.Downloaded != 10<<20 {
		t.Fatalf("completed download from history not restored: ok=%v %+v", ok, snap)
	}
	for _, seg := range snap.Segments {
		if seg.Current != seg.End || seg.State != SegmentFinished {
			t.Fatalf("restored completed download shows unfinished segment %+v", seg)
		}
	}
}

func TestSpeedLimitChangeAppliesToRunningDownload(t *testing.T) {
	if testing.Short() {
		t.Skip("measures real throughput for several seconds")
	}
	opts := rangedOptions(60<<20, 55)
	opts.PerConnectionBytesPerSec = 4 << 20
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	waitProgress(t, h.m, id, 2<<20)
	limit := Limits{MaxConnections: 4, MaxConcurrentDownloads: 3, RetryCount: 5, ReadTimeout: 5 * time.Second, SpeedLimitBytesPerSec: 1_000_000}
	h.m.UpdateLimits(limit)
	time.Sleep(time.Second)
	before, _ := h.m.Get(id)
	time.Sleep(2 * time.Second)
	after, _ := h.m.Get(id)
	rate := float64(after.Downloaded-before.Downloaded) / 2
	if rate > 1_600_000 || rate < 500_000 {
		t.Fatalf("measured %.0f B/s after limiting to 1 MB/s", rate)
	}
	_ = h.m.Cancel(id, true)
}
