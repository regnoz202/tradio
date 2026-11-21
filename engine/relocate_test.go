package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/regnoz202/tradio/engine/testutil"
)

func addToRoot(t *testing.T, h *harness, root, url string, connections int) DownloadID {
	t.Helper()
	id, err := h.m.Add(context.Background(), AddRequest{URL: url, Directory: root, CategoryFolders: true, MaxConnections: connections})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRelocateMovesDownloadsUnderOldRoot(t *testing.T) {
	done := testutil.NewServer(t, rangedOptions(2<<20, 60))
	slowOpts := rangedOptions(8<<20, 61)
	slowOpts.PerConnectionBytesPerSec = 1 << 20
	slow := testutil.NewServer(t, slowOpts)
	h := newHarness(t, func(c *Config) { c.Limits.MaxConcurrentDownloads = 3 })
	oldRoot := filepath.Join(h.dir, "old")
	newRoot := filepath.Join(h.dir, "new")
	outside := filepath.Join(h.dir, "elsewhere")

	completed := addToRoot(t, h, oldRoot, done.FileURL(), 4)
	waitStatus(t, h.m, completed, StatusCompleted)
	running := addToRoot(t, h, oldRoot, slow.FileURL(), 2)
	paused := addToRoot(t, h, oldRoot, slow.FileURL(), 2)
	waitProgress(t, h.m, paused, 256<<10)
	_ = h.m.Pause(paused)
	untouched := addToRoot(t, h, outside, done.FileURL(), 1)
	waitStatus(t, h.m, untouched, StatusCompleted)
	waitProgress(t, h.m, running, 256<<10)

	foreign := filepath.Join(oldRoot, "Other", "notes.txt")
	if err := os.WriteFile(foreign, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(newRoot, "Other"), 0o755); err != nil {
		t.Fatal(err)
	}
	clash := filepath.Join(newRoot, "Other", "file")
	if err := os.WriteFile(clash, []byte("already here"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := h.m.Relocate(context.Background(), oldRoot, newRoot)
	if err != nil || result.Moved != 3 || len(result.Failed) != 0 {
		t.Fatalf("result %+v err %v", result, err)
	}

	c, _ := h.m.Get(completed)
	if c.Directory != filepath.Join(newRoot, "Other") || c.FileName != "file (1)" {
		t.Fatalf("completed moved to %s / %s", c.Directory, c.FileName)
	}
	assertFileHash(t, filepath.Join(c.Directory, c.FileName), done.Payload())
	assertFileHash(t, clash, []byte("already here"))
	assertFileHash(t, foreign, []byte("mine"))
	if hist, _ := h.store.Load(); len(hist) != 2 {
		t.Fatalf("history entries %d", len(hist))
	}

	if s, _ := h.m.Get(untouched); s.Directory != filepath.Join(outside, "Other") {
		t.Fatalf("download outside the old root moved: %s", s.Directory)
	}

	r := waitStatus(t, h.m, running, StatusCompleted, StatusFailed)
	if r.Status != StatusCompleted || !IsWithin(r.Directory, newRoot) {
		t.Fatalf("running download %s in %s code %s", r.Status, r.Directory, r.ErrorCode)
	}
	assertFileHash(t, filepath.Join(r.Directory, r.FileName), slow.Payload())

	p, _ := h.m.Get(paused)
	if p.Status != StatusPaused || !IsWithin(p.Directory, newRoot) {
		t.Fatalf("paused download %s in %s", p.Status, p.Directory)
	}
	if _, err := os.Stat(filepath.Join(p.Directory, p.FileName+PartFileSuffix)); err != nil {
		t.Fatalf("part file not moved: %v", err)
	}
	_ = h.m.Resume(paused)
	p = waitStatus(t, h.m, paused, StatusCompleted, StatusFailed)
	if p.Status != StatusCompleted {
		t.Fatalf("paused download after move: %s %s", p.Status, p.ErrorCode)
	}
	assertFileHash(t, filepath.Join(p.Directory, p.FileName), slow.Payload())

	if _, err := os.Stat(oldRoot); err != nil {
		t.Fatal("old root with a foreign file must be kept")
	}
	if saved, ok := h.store.get(paused); ok && !IsWithin(saved.Directory, newRoot) {
		t.Fatalf("state not updated: %s", saved.Directory)
	}
}

func TestRelocateRemovesEmptyOldFolders(t *testing.T) {
	srv := testutil.NewServer(t, rangedOptions(1<<20, 62))
	h := newHarness(t)
	oldRoot := filepath.Join(h.dir, "old")
	newRoot := filepath.Join(h.dir, "new")
	id := addToRoot(t, h, oldRoot, srv.FileURL(), 2)
	waitStatus(t, h.m, id, StatusCompleted)
	queued := addToRoot(t, h, oldRoot, "https://unreachable.invalid/x.zip", 1)
	_ = h.m.Pause(queued)
	result, err := h.m.Relocate(context.Background(), oldRoot, newRoot)
	if err != nil || result.Moved != 2 {
		t.Fatalf("result %+v err %v", result, err)
	}
	if _, err := os.Stat(oldRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("empty old root should be removed")
	}
	if q, _ := h.m.Get(queued); q.Directory != newRoot {
		t.Fatalf("unstarted download directory %s", q.Directory)
	}
	if again, err := h.m.Relocate(context.Background(), newRoot, newRoot); err != nil || again.Moved != 0 {
		t.Fatal("same root must be a no-op")
	}
}

func TestMoveFileCopiesAcrossVolumes(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.bin")
	data := testutil.Payload(3<<20+7, 63)
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	crossDevice := func(string, string) error { return &os.LinkError{Op: "rename", Err: syscall.EXDEV} }
	linkFile, renameFile = crossDevice, crossDevice
	defer func() { linkFile, renameFile = os.Link, os.Rename }()
	dst := filepath.Join(dir, "b.bin")
	if err := moveFile(context.Background(), src, dst); err != nil {
		t.Fatal(err)
	}
	assertFileHash(t, dst, data)
	if _, err := os.Stat(src); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("source must be removed after a verified copy")
	}
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := moveFile(context.Background(), src, dst); !errors.Is(err, os.ErrExist) {
		t.Fatalf("existing destination must not be overwritten: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := copyThenRemove(ctx, src, filepath.Join(dir, "c.bin")); err == nil {
		t.Fatal("canceled copy must fail")
	}
	if _, err := os.Stat(filepath.Join(dir, "c.bin")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("partial copy must be removed")
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("source must survive a failed copy")
	}
}

func TestRelocateRefusedWhileBusyOrClosed(t *testing.T) {
	h := newHarness(t)
	h.m.mu.Lock()
	h.m.relocating = true
	h.m.mu.Unlock()
	if _, err := h.m.Relocate(context.Background(), "a", "b"); !errors.Is(err, ErrRelocating) {
		t.Fatalf("err %v", err)
	}
	id, err := h.m.Add(context.Background(), AddRequest{URL: "https://x.test/a.zip", Directory: h.dir, StartImmediately: true})
	if err != nil {
		t.Fatal(err)
	}
	if s, _ := h.m.Get(id); s.Status != StatusQueued {
		t.Fatalf("start during relocation: %s", s.Status)
	}
	if err := h.m.Start(id); !errors.Is(err, ErrRelocating) {
		t.Fatalf("start: %v", err)
	}
	h.m.mu.Lock()
	h.m.relocating = false
	h.m.mu.Unlock()
	_ = h.m.Shutdown(context.Background())
	if _, err := h.m.Relocate(context.Background(), "a", "b"); !errors.Is(err, ErrShutdown) {
		t.Fatalf("closed: %v", err)
	}
}

func TestIsWithin(t *testing.T) {
	root := filepath.Join("C:", "dl")
	cases := map[string]bool{
		root:                             true,
		filepath.Join(root, "Video"):     true,
		filepath.Join(root, "..", "dl2"): false,
		filepath.Join("C:", "dl2"):       false,
		filepath.Join(root, "..dots"):    true,
	}
	for dir, want := range cases {
		if got := IsWithin(dir, root); got != want {
			t.Fatalf("%s within %s: got %v", dir, root, got)
		}
	}
}
