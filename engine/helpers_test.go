package engine

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine/clock"
	"github.com/regnoz202/tradio/engine/testutil"
)

type fakeStore struct {
	mu      sync.Mutex
	saved   map[DownloadID]SavedDownload
	history []SavedDownload
	saves   int
	frozen  bool
	onSave  func(SavedDownload) error
}

func (s *fakeStore) freeze() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frozen = true
}

func (s *fakeStore) unfreeze() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frozen = false
}

func newFakeStore() *fakeStore {
	return &fakeStore{saved: make(map[DownloadID]SavedDownload)}
}

func (s *fakeStore) Save(d SavedDownload) error {
	s.mu.Lock()
	hook := s.onSave
	s.mu.Unlock()
	if hook != nil {
		if err := hook(d); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return nil
	}
	s.saves++
	s.saved[d.ID] = d
	return nil
}

func (s *fakeStore) Delete(id DownloadID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen {
		return nil
	}
	delete(s.saved, id)
	return nil
}

func (s *fakeStore) LoadAll() ([]SavedDownload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]SavedDownload, 0, len(s.saved))
	for _, d := range s.saved {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AddedAt.Before(out[j].AddedAt) })
	return out, nil
}

func (s *fakeStore) Append(d SavedDownload) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = append(s.history, d)
	return nil
}

func (s *fakeStore) Remove(id DownloadID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, h := range s.history {
		if h.ID == id {
			s.history = append(s.history[:i], s.history[i+1:]...)
			break
		}
	}
	return nil
}

func (s *fakeStore) Load() ([]SavedDownload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SavedDownload(nil), s.history...), nil
}

func (s *fakeStore) get(id DownloadID) (SavedDownload, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.saved[id]
	return d, ok
}

type harness struct {
	t     *testing.T
	dir   string
	store *fakeStore
	cfg   Config
	m     *Manager
}

func newHarness(t *testing.T, mutate ...func(*Config)) *harness {
	t.Helper()
	h := &harness{t: t, dir: t.TempDir(), store: newFakeStore()}
	h.cfg = Config{
		Store:            h.store,
		History:          h.store,
		PersistInterval:  20 * time.Millisecond,
		ProgressInterval: 20 * time.Millisecond,
		Limits:           Limits{MaxConnections: 8, MaxConcurrentDownloads: 3, RetryCount: 5, ReadTimeout: 5 * time.Second},
		Random:           func() float64 { return 0.5 },
	}
	for _, fn := range mutate {
		fn(&h.cfg)
	}
	h.m = h.newManager()
	return h
}

func (h *harness) newManager() *Manager {
	h.t.Helper()
	m, err := NewManager(h.cfg)
	if err != nil {
		h.t.Fatalf("new manager: %v", err)
	}
	h.t.Cleanup(func() { _ = m.Shutdown(context.Background()) })
	return m
}

func (h *harness) add(url string, connections int) DownloadID {
	h.t.Helper()
	id, err := h.m.Add(context.Background(), AddRequest{URL: url, Directory: h.dir, MaxConnections: connections})
	if err != nil {
		h.t.Fatalf("add: %v", err)
	}
	return id
}

func autoAdvanceClock(t *testing.T) func(*Config) {
	return func(c *Config) {
		fake := clock.NewFake(time.Date(2026, 11, 14, 0, 0, 0, 0, time.UTC))
		c.Clock = fake
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				select {
				case <-stop:
					return
				case <-time.After(time.Millisecond):
					fake.AdvanceToNextTimer()
				}
			}
		}()
		t.Cleanup(func() { close(stop); <-done })
	}
}

func waitStatus(t *testing.T, m *Manager, id DownloadID, want ...Status) Snapshot {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	var last Snapshot
	for time.Now().Before(deadline) {
		snap, ok := m.Get(id)
		if ok {
			last = snap
			for _, w := range want {
				if snap.Status == w {
					return snap
				}
			}
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("download %s never reached %v, last status %s code %s", id, want, last.Status, last.ErrorCode)
	return Snapshot{}
}

func waitProgress(t *testing.T, m *Manager, id DownloadID, minBytes int64) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		if snap, ok := m.Get(id); ok && (snap.Downloaded >= minBytes || snap.Status == StatusCompleted) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("download %s never reached %d bytes", id, minBytes)
}

func assertFileHash(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read result: %v", err)
	}
	if testutil.SHA256(got) != testutil.SHA256(want) {
		t.Fatalf("hash mismatch for %s: got %d bytes, want %d bytes", filepath.Base(path), len(got), len(want))
	}
}

func assertNoPartFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), PartFileSuffix) {
			t.Fatalf("part file left behind: %s", e.Name())
		}
	}
}
