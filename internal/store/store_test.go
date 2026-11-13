package store

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestAtomicWriteReplacesContent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "file.json")
	if err := WriteFileAtomic(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(path, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "two" {
		t.Fatalf("content %q", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("leftover files %v", entries)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(path)
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", info.Mode())
		}
	}
}

func TestCrashBeforeRenameKeepsPreviousFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := WriteFileAtomic(path, []byte(`{"valid":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	renameFile = func(string, string) error { return errors.New("simulated crash") }
	defer func() { renameFile = os.Rename }()
	if err := WriteFileAtomic(path, []byte(`{"valid":false`), 0o600); err == nil {
		t.Fatal("expected failure")
	}
	got, _ := os.ReadFile(path)
	if string(got) != `{"valid":true}` {
		t.Fatalf("previous content lost: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("temp file left: %v", entries)
	}
}

func TestAtomicWriteFailsForBadDirectory(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	_ = os.WriteFile(blocker, []byte("x"), 0o600)
	if err := WriteFileAtomic(filepath.Join(blocker, "a.json"), []byte("x"), 0o600); err == nil {
		t.Fatal("expected error")
	}
}

func sample(id string) engine.SavedDownload {
	return engine.SavedDownload{
		Version: 1, ID: engine.DownloadID(id), URL: "https://x.test/a.zip", Status: engine.StatusPaused,
		Size: 10, AcceptRanges: true, Segments: []engine.SegmentRange{{Start: 0, Current: 4, End: 10}},
		AddedAt: time.Date(2026, 11, 14, 7, 31, 0, 0, time.UTC),
	}
}

func TestDownloadStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := NewDownloadStore(dir, quietLogger())
	if loaded, err := s.LoadAll(); err != nil || len(loaded) != 0 {
		t.Fatalf("empty dir: %v %v", loaded, err)
	}
	if err := s.Save(sample("abc")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(sample("def")); err != nil {
		t.Fatal(err)
	}
	loaded, err := s.LoadAll()
	if err != nil || len(loaded) != 2 || loaded[0].Segments[0].Current != 4 {
		t.Fatalf("loaded %+v %v", loaded, err)
	}
	if err := s.Delete("abc"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("abc"); err != nil {
		t.Fatal("deleting twice must succeed")
	}
	if loaded, _ := s.LoadAll(); len(loaded) != 1 {
		t.Fatalf("after delete %d", len(loaded))
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(filepath.Join(dir, "def.json"))
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", info.Mode())
		}
	}
}

func TestDownloadStoreRejectsBadIDs(t *testing.T) {
	s := NewDownloadStore(t.TempDir(), quietLogger())
	for _, id := range []string{"../evil", "", "a/b"} {
		if err := s.Save(sample(id)); err == nil {
			t.Fatalf("accepted id %q", id)
		}
		if err := s.Delete(engine.DownloadID(id)); err == nil {
			t.Fatalf("delete accepted id %q", id)
		}
	}
}

func TestCorruptAndNewerStateFiles(t *testing.T) {
	dir := t.TempDir()
	s := NewDownloadStore(dir, quietLogger())
	_ = s.Save(sample("good"))
	_ = os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{not json"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "mismatch.json"), []byte(`{"version":1,"id":"other"}`), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "future.json"), []byte(`{"version":99,"id":"future"}`), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "leftover.json.123.tmp"), []byte("x"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o600)
	_ = os.Mkdir(filepath.Join(dir, "sub.json"), 0o700)
	loaded, err := s.LoadAll()
	if err != nil {
		t.Fatal(err)
	}
	byID := map[engine.DownloadID]engine.SavedDownload{}
	for _, d := range loaded {
		byID[d.ID] = d
	}
	if len(loaded) != 3 || !byID["bad"].Corrupt || !byID["mismatch"].Corrupt || byID["good"].Corrupt {
		t.Fatalf("loaded %+v", loaded)
	}
	if _, err := os.Stat(filepath.Join(dir, "leftover.json.123.tmp")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temp file not cleaned")
	}
}

func TestHistoryStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	h := NewHistoryStore(path, quietLogger())
	if items, err := h.Load(); err != nil || len(items) != 0 {
		t.Fatal("empty history")
	}
	withCookie := sample("one")
	withCookie.Headers = map[string][]string{"Cookie": {"secret"}}
	if err := h.Append(withCookie); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < historyLimit+5; i++ {
		_ = h.Append(sample("x"))
	}
	items, _ := h.Load()
	if len(items) != historyLimit {
		t.Fatalf("history length %d", len(items))
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "secret") {
		t.Fatal("cookie stored in history")
	}
	_ = h.Remove("x")
	if items, _ := h.Load(); len(items) != 0 {
		t.Fatalf("after remove %d", len(items))
	}
	_ = os.WriteFile(path, []byte("garbage"), 0o600)
	if items, err := h.Load(); err != nil || items != nil {
		t.Fatal("corrupt history should load empty")
	}
	_ = os.WriteFile(path, []byte(`{"version":7,"downloads":[]}`), 0o600)
	if items, err := h.Load(); err != nil || items != nil {
		t.Fatal("newer history ignored")
	}
}
