package engine

import (
	"context"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine/testutil"
)

const benchPerConnectionRate = 2_000_000

func timeDownload(tb testing.TB, size int64, connections int) time.Duration {
	tb.Helper()
	opts := rangedOptions(size, 77)
	opts.PerConnectionBytesPerSec = benchPerConnectionRate
	srv := testutil.NewServer(tb, opts)
	m, err := NewManager(Config{Limits: Limits{MaxConnections: connections, MaxConcurrentDownloads: 1, RetryCount: 5}})
	if err != nil {
		tb.Fatal(err)
	}
	defer func() { _ = m.Shutdown(context.Background()) }()
	events, unsubscribe := m.Subscribe()
	defer unsubscribe()
	started := time.Now()
	if _, err := m.Add(context.Background(), AddRequest{URL: srv.FileURL(), Directory: tb.TempDir(), MaxConnections: connections}); err != nil {
		tb.Fatal(err)
	}
	for e := range events {
		switch e.Kind {
		case EventCompleted:
			return time.Since(started)
		case EventFailed:
			tb.Fatalf("download failed: %s", e.Download.ErrorCode)
		}
	}
	tb.Fatal("event stream closed")
	return 0
}

func TestEightConnectionsAtLeastFourTimesFaster(t *testing.T) {
	if testing.Short() {
		t.Skip("takes several seconds")
	}
	const size = 10_000_000
	single := timeDownload(t, size, 1)
	eight := timeDownload(t, size, 8)
	speedup := float64(single) / float64(eight)
	t.Logf("1 connection %v, 8 connections %v, speedup %.2fx", single, eight, speedup)
	if speedup < 4 {
		t.Fatalf("speedup %.2fx is below 4x", speedup)
	}
}

func BenchmarkDownload40MB(b *testing.B) {
	const size = 40_000_000
	for _, connections := range []int{1, 8} {
		b.Run(map[int]string{1: "1conn", 8: "8conn"}[connections], func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				elapsed := timeDownload(b, size, connections)
				b.ReportMetric(float64(size)/elapsed.Seconds(), "bytes/s")
			}
		})
	}
}
