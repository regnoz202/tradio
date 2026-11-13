package engine

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine/testutil"
)

var integritySizes = []int64{1, 1<<20 - 1, 7<<20 + 13, 64 << 20}
var integrityConnections = []int{1, 2, 8, 32}

func rangedOptions(size int64, seed uint64) testutil.Options {
	return testutil.Options{
		Size: size, Seed: seed, SupportsRanges: true, SendContentLength: true,
		ETag: `"v1"`, LastModified: time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC),
	}
}

func forEachIntegrityCase(t *testing.T, run func(t *testing.T, size int64, connections int)) {
	for _, size := range integritySizes {
		for _, connections := range integrityConnections {
			if testing.Short() && size > 8<<20 {
				continue
			}
			t.Run(fmt.Sprintf("size=%d/conn=%d", size, connections), func(t *testing.T) {
				run(t, size, connections)
			})
		}
	}
}

func TestIntegrityPlainDownload(t *testing.T) {
	forEachIntegrityCase(t, func(t *testing.T, size int64, connections int) {
		srv := testutil.NewServer(t, rangedOptions(size, uint64(size)))
		h := newHarness(t)
		id := h.add(srv.FileURL(), connections)
		snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
		if snap.Status != StatusCompleted {
			t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
		}
		assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
		assertNoPartFiles(t, snap.Directory)
		if _, ok := h.store.get(id); ok {
			t.Fatal("state file not deleted after completion")
		}
	})
}

func TestIntegrityConnectionDrops(t *testing.T) {
	forEachIntegrityCase(t, func(t *testing.T, size int64, connections int) {
		seed := uint64(size) + uint64(connections)
		t.Logf("seed %d", seed)
		rng := rand.New(rand.NewPCG(seed, 1))
		opts := rangedOptions(size, seed)
		opts.DropAfterBytes = 1 + rng.Int64N(max(1, size/3))
		opts.DropCount = 1 + rng.IntN(4)
		srv := testutil.NewServer(t, opts)
		h := newHarness(t, autoAdvanceClock(t), func(c *Config) { c.Limits.RetryCount = 10 })
		id := h.add(srv.FileURL(), connections)
		snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
		if snap.Status != StatusCompleted {
			t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
		}
		assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
	})
}

func TestIntegrityPauseResume(t *testing.T) {
	forEachIntegrityCase(t, func(t *testing.T, size int64, connections int) {
		seed := uint64(size) * 3
		t.Logf("seed %d", seed)
		rng := rand.New(rand.NewPCG(seed, 2))
		opts := rangedOptions(size, seed)
		opts.PerConnectionBytesPerSec = throttleForSeconds(size, connections, 1)
		srv := testutil.NewServer(t, opts)
		h := newHarness(t)
		id := h.add(srv.FileURL(), connections)
		waitProgress(t, h.m, id, rng.Int64N(size))
		_ = h.m.Pause(id)
		waitStatus(t, h.m, id, StatusPaused, StatusCompleted)
		time.Sleep(20 * time.Millisecond)
		_ = h.m.Resume(id)
		snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
		if snap.Status != StatusCompleted {
			t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
		}
		assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
	})
}

func TestIntegrityCrashSimulation(t *testing.T) {
	forEachIntegrityCase(t, func(t *testing.T, size int64, connections int) {
		if size < 2 {
			t.Skip("completes before a crash can be simulated")
		}
		seed := uint64(size) * 7
		opts := rangedOptions(size, seed)
		opts.PerConnectionBytesPerSec = throttleForSeconds(size, connections, 1)
		srv := testutil.NewServer(t, opts)
		h := newHarness(t, func(c *Config) { c.ResumeOnStart = true })
		id := h.add(srv.FileURL(), connections)
		waitProgress(t, h.m, id, size/3)
		time.Sleep(60 * time.Millisecond)
		h.store.freeze()
		crash(h.m)
		h.store.unfreeze()
		second := h.newManager()
		snap := waitStatus(t, second, id, StatusCompleted, StatusFailed)
		if snap.Status != StatusCompleted {
			t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
		}
		assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
	})
}

func throttleForSeconds(size int64, connections int, seconds int64) int64 {
	effective := max(1, min(int64(connections), size/MinSplitSize))
	return max(32<<10, size/effective/seconds)
}

func crash(m *Manager) {
	m.mu.Lock()
	m.closed = true
	m.mu.Unlock()
	m.stop()
	m.wg.Wait()
}

func TestIntegrityExtraBytesNeverWritten(t *testing.T) {
	opts := rangedOptions(7<<20+13, 99)
	opts.SendExtraBytes = 300 << 10
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 8)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestIntegrityWrongContentRangeStartRetried(t *testing.T) {
	opts := rangedOptions(7<<20+13, 98)
	opts.WrongContentRangeStartN = 3
	srv := testutil.NewServer(t, opts)
	h := newHarness(t, autoAdvanceClock(t))
	id := h.add(srv.FileURL(), 8)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestIntegrityNoRangeServer(t *testing.T) {
	for _, withLength := range []bool{true, false} {
		t.Run(fmt.Sprintf("contentLength=%v", withLength), func(t *testing.T) {
			srv := testutil.NewServer(t, testutil.Options{Size: 3<<20 + 7, Seed: 5, SendContentLength: withLength})
			h := newHarness(t)
			id := h.add(srv.FileURL(), 8)
			snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
			if snap.Status != StatusCompleted || snap.Resumable {
				t.Fatalf("status %s resumable %v code %s", snap.Status, snap.Resumable, snap.ErrorCode)
			}
			assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
		})
	}
}

func TestIntegrityEmptyFile(t *testing.T) {
	srv := testutil.NewServer(t, testutil.Options{Size: 0, SupportsRanges: true, SendContentLength: true})
	h := newHarness(t)
	id := h.add(srv.FileURL(), 8)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), nil)
}

func TestIntegrityGzipBodySavedAsServed(t *testing.T) {
	opts := rangedOptions(2<<20, 4)
	opts.GzipBody = true
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	for _, r := range srv.Requests() {
		if got := r.Header.Get("Accept-Encoding"); got != "identity" {
			t.Fatalf("request asked for encoding %q", got)
		}
	}
	served := testutil.Gzip(srv.Payload())
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), served)
}
