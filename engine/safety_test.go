package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine/testutil"
)

func TestExistingFileIsNeverOverwritten(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(3<<20, 10))
	h := newHarness(t)
	existing := []byte("precious user data")
	if err := os.WriteFile(filepath.Join(h.dir, "file.zip"), existing, 0o644); err != nil {
		t.Fatal(err)
	}
	id, err := h.m.Add(context.Background(), AddRequest{URL: srv.FileURL(), Directory: h.dir, FileName: "file.zip", MaxConnections: 4})
	if err != nil {
		t.Fatal(err)
	}
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.FileName != "file (1).zip" {
		t.Fatalf("saved as %q", snap.FileName)
	}
	assertFileHash(t, filepath.Join(h.dir, "file.zip"), existing)
	assertFileHash(t, filepath.Join(h.dir, "file (1).zip"), srv.Payload())
}

func TestForeignPartFileIsNotTruncated(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(3<<20, 11))
	h := newHarness(t)
	foreign := []byte("someone else's partial download")
	foreignPath := filepath.Join(h.dir, "file.zip"+PartFileSuffix)
	if err := os.WriteFile(foreignPath, foreign, 0o644); err != nil {
		t.Fatal(err)
	}
	id, _ := h.m.Add(context.Background(), AddRequest{URL: srv.FileURL(), Directory: h.dir, FileName: "file.zip"})
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.FileName != "file (1).zip" {
		t.Fatalf("saved as %q", snap.FileName)
	}
	assertFileHash(t, foreignPath, foreign)
}

func TestCollisionAtCompletionPicksNewName(t *testing.T) {
	opts := rangedOptions(4<<20, 12)
	opts.PerConnectionBytesPerSec = 4 << 20
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id, _ := h.m.Add(context.Background(), AddRequest{URL: srv.FileURL(), Directory: h.dir, FileName: "late.bin", MaxConnections: 1})
	waitProgress(t, h.m, id, 1)
	intruder := []byte("created while downloading")
	if err := os.WriteFile(filepath.Join(h.dir, "late.bin"), intruder, 0o644); err != nil {
		t.Fatal(err)
	}
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.FileName != "late (1).bin" {
		t.Fatalf("final name %q", snap.FileName)
	}
	assertFileHash(t, filepath.Join(h.dir, "late.bin"), intruder)
	assertFileHash(t, filepath.Join(h.dir, "late (1).bin"), srv.Payload())
}

func TestSourceChangedOnResume(t *testing.T) {
	opts := rangedOptions(8<<20, 13)
	opts.PerConnectionBytesPerSec = 2 << 20
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	waitProgress(t, h.m, id, 1<<20)
	if err := h.m.Pause(id); err != nil {
		t.Fatal(err)
	}
	snap := waitStatus(t, h.m, id, StatusPaused)
	time.Sleep(50 * time.Millisecond)
	partPath := filepath.Join(snap.Directory, snap.FileName+PartFileSuffix)
	before, err := os.ReadFile(partPath)
	if err != nil {
		t.Fatal(err)
	}
	srv.ChangeContent()
	if err := h.m.Resume(id); err != nil {
		t.Fatal(err)
	}
	snap = waitStatus(t, h.m, id, StatusFailed, StatusCompleted)
	if snap.ErrorCode != CodeSourceChanged {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, partPath, before)
	if _, err := os.Stat(filepath.Join(snap.Directory, snap.FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("final file must not exist")
	}
}

func TestRestartFromZeroAfterSourceChange(t *testing.T) {
	opts := rangedOptions(4<<20, 14)
	opts.PerConnectionBytesPerSec = 2 << 20
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 2)
	waitProgress(t, h.m, id, 512<<10)
	_ = h.m.Pause(id)
	waitStatus(t, h.m, id, StatusPaused)
	srv.ChangeContent()
	_ = h.m.Resume(id)
	waitStatus(t, h.m, id, StatusFailed)
	if err := h.m.RestartFromZero(id); err != nil {
		t.Fatal(err)
	}
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
	assertNoPartFiles(t, snap.Directory)
}

func TestIfRangeReturning200MeansSourceChanged(t *testing.T) {
	opts := rangedOptions(4<<20, 15)
	opts.IgnoreRangeReturn200 = true
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 4)
	snap := waitStatus(t, h.m, id, StatusFailed, StatusCompleted)
	if snap.ErrorCode != CodeSourceChanged {
		t.Fatalf("code %s", snap.ErrorCode)
	}
	if _, err := os.Stat(filepath.Join(snap.Directory, snap.FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("final file must not exist")
	}
}

func TestDiskFullDuringWrite(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(6<<20, 16))
	opener := &recordingOpener{failAt: 2 << 20}
	h := newHarness(t, func(c *Config) { c.Files = opener })
	id := h.add(srv.FileURL(), 4)
	snap := waitStatus(t, h.m, id, StatusFailed, StatusCompleted)
	if snap.ErrorCode != CodeDiskFull {
		t.Fatalf("status %s code %s", snap.Status, snap.ErrorCode)
	}
	deadline := time.Now().Add(10 * time.Second)
	saved, ok := h.store.get(id)
	for (!ok || saved.Status != StatusFailed) && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
		saved, ok = h.store.get(id)
	}
	if !ok || saved.Status != StatusFailed || saved.ErrorCode != CodeDiskFull {
		t.Fatalf("state not saved: %+v", saved)
	}
	if _, err := os.Stat(filepath.Join(snap.Directory, snap.FileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("final file must not exist")
	}
}

func TestFreeSpaceCheckFailsBeforeCreatingFiles(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(6<<20, 17))
	h := newHarness(t, func(c *Config) {
		c.FreeSpace = func(string) (int64, error) { return 6<<20 + 1, nil }
	})
	id := h.add(srv.FileURL(), 4)
	snap := waitStatus(t, h.m, id, StatusFailed)
	if snap.ErrorCode != CodeDiskFull {
		t.Fatalf("code %s", snap.ErrorCode)
	}
	entries, _ := os.ReadDir(h.dir)
	if len(entries) != 0 {
		t.Fatalf("files created: %v", entries)
	}
}

func TestFreeSpaceErrorIsIgnored(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(1<<20, 18))
	h := newHarness(t, func(c *Config) {
		c.FreeSpace = func(string) (int64, error) { return 0, errors.New("unsupported") }
	})
	id := h.add(srv.FileURL(), 4)
	if snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed); snap.Status != StatusCompleted {
		t.Fatalf("status %s", snap.Status)
	}
}

func TestDestinationNotWritable(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(1<<20, 19))
	h := newHarness(t)
	blocker := filepath.Join(h.dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	id, _ := h.m.Add(context.Background(), AddRequest{URL: srv.FileURL(), Directory: filepath.Join(blocker, "sub")})
	snap := waitStatus(t, h.m, id, StatusFailed)
	if snap.ErrorCode != CodeDestinationNotWritable {
		t.Fatalf("code %s", snap.ErrorCode)
	}
}

func TestSavedOffsetsNeverExceedSyncedBytes(t *testing.T) {
	opts := rangedOptions(16<<20, 20)
	opts.PerConnectionBytesPerSec = 3 << 20
	srv := testutil.NewServer(t, opts)
	opener := &recordingOpener{}
	var (
		violationsMu sync.Mutex
		violations   []string
	)
	h := newHarness(t, func(c *Config) { c.Files = opener })
	h.store.mu.Lock()
	h.store.onSave = func(saved SavedDownload) error {
		file := opener.last()
		if file == nil {
			return nil
		}
		for _, seg := range saved.Segments {
			if seg.Current > seg.Start && !file.syncedCovers(seg.Start, seg.Current) {
				violationsMu.Lock()
				violations = append(violations, "unsynced range saved")
				violationsMu.Unlock()
			}
		}
		return nil
	}
	h.store.mu.Unlock()
	id := h.add(srv.FileURL(), 8)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s", snap.Status)
	}
	violationsMu.Lock()
	defer violationsMu.Unlock()
	if len(violations) > 0 {
		t.Fatalf("%d saves recorded unsynced offsets", len(violations))
	}
	h.store.mu.Lock()
	saves := h.store.saves
	h.store.mu.Unlock()
	if saves < 3 {
		t.Fatalf("only %d saves happened", saves)
	}
}

func TestWorkerStopsAtMovedEnd(t *testing.T) {
	opts := rangedOptions(32<<20+5, 21)
	opts.PerConnectionBytesPerSec = 16 << 20
	srv := testutil.NewServer(t, opts)
	opener := &recordingOpener{}
	h := newHarness(t, func(c *Config) { c.Files = opener })
	id := h.add(srv.FileURL(), 8)
	snap := waitStatus(t, h.m, id, StatusCompleted, StatusFailed)
	if snap.Status != StatusCompleted {
		t.Fatalf("status %s", snap.Status)
	}
	file := opener.last()
	if err := file.overlappingWrites(); err != nil {
		t.Fatal(err)
	}
	if file.bytesWritten() != 32<<20+5 {
		t.Fatalf("wrote %d bytes", file.bytesWritten())
	}
	assertFileHash(t, filepath.Join(snap.Directory, snap.FileName), srv.Payload())
}

func TestPartFileMissingOnResume(t *testing.T) {
	opts := rangedOptions(8<<20, 22)
	opts.PerConnectionBytesPerSec = 2 << 20
	srv := testutil.NewServer(t, opts)
	h := newHarness(t)
	id := h.add(srv.FileURL(), 2)
	waitProgress(t, h.m, id, 256<<10)
	_ = h.m.Pause(id)
	snap := waitStatus(t, h.m, id, StatusPaused)
	time.Sleep(50 * time.Millisecond)
	if err := os.Remove(filepath.Join(snap.Directory, snap.FileName+PartFileSuffix)); err != nil {
		t.Fatal(err)
	}
	_ = h.m.Resume(id)
	snap = waitStatus(t, h.m, id, StatusFailed)
	if snap.ErrorCode != CodePartFileMissing {
		t.Fatalf("code %s", snap.ErrorCode)
	}
}

func TestCorruptStateIsReportedAndOthersLoad(t *testing.T) {
	h := newHarness(t)
	h.store.saved["bad"] = SavedDownload{ID: "bad", Corrupt: true}
	h.store.saved["good"] = SavedDownload{Version: 1, ID: "good", URL: "https://x.test/a.zip", Status: StatusPaused, Size: -1, MaxConnections: 4}
	h.store.saved["broken-segments"] = SavedDownload{Version: 1, ID: "broken-segments", URL: "https://x.test/b.zip", Status: StatusPaused, Size: 10, AcceptRanges: true, Prepared: true, Segments: []SegmentRange{{0, 5, 4}}}
	m := h.newManager()
	bad, _ := m.Get("bad")
	broken, _ := m.Get("broken-segments")
	good, ok := m.Get("good")
	if bad.ErrorCode != CodeStateCorrupt || broken.ErrorCode != CodeStateCorrupt || !ok || good.Status != StatusPaused {
		t.Fatalf("bad %+v broken %+v good %+v", bad, broken, good)
	}
	if err := m.Retry("bad"); err == nil {
		t.Fatal("retry of corrupt state must fail")
	}
	if err := m.Cancel("bad", true); err != nil {
		t.Fatal(err)
	}
}
