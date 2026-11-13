package settings

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func testRoot(t *testing.T) string {
	return filepath.Join(t.TempDir(), "Tradio Downloads")
}

func TestDefaults(t *testing.T) {
	root := testRoot(t)
	d := Defaults(root)
	if d.Language != "en" || d.MaxConnections != 8 || d.MaxConcurrentDownloads != 3 || !d.SortIntoCategoryFolders ||
		!d.CloseToTray || d.LaunchAtLogin || !d.NotifyOnComplete || !d.ResumeOnStart || d.SpeedLimitEnabled ||
		d.SpeedLimitMBps != 10 || d.RetryCount != 5 || d.ReadTimeoutSeconds != 30 || !d.PasteStartsDownload ||
		!d.ClipboardDetection || !d.ExtensionEnabled || d.ExtensionPort != 0 || d.FocusOnCapture ||
		d.RowDensity != "comfortable" || d.Theme != "dark" || d.DownloadRoot != root {
		t.Fatalf("defaults %+v", d)
	}
	if d.Normalize(root) != d {
		t.Fatal("defaults must already be normalized")
	}
}

func TestNormalizeClampsEveryField(t *testing.T) {
	root := testRoot(t)
	s := Settings{
		Language: "fr", DownloadRoot: "relative/path", MaxConnections: 99, MaxConcurrentDownloads: 0,
		SpeedLimitMBps: 5000, RetryCount: -2, ReadTimeoutSeconds: 1, ExtensionPort: 70000,
		RowDensity: "tiny", Theme: "light",
	}.Normalize(root)
	if s.Language != "en" || s.DownloadRoot != filepath.Clean(root) || s.MaxConnections != 32 ||
		s.MaxConcurrentDownloads != 1 || s.SpeedLimitMBps != 1000 || s.RetryCount != 0 ||
		s.ReadTimeoutSeconds != 5 || s.ExtensionPort != 65535 || s.RowDensity != "comfortable" || s.Theme != "dark" {
		t.Fatalf("normalized %+v", s)
	}
	low := Settings{MaxConnections: 0, MaxConcurrentDownloads: 50, SpeedLimitMBps: 0.01, RetryCount: 40, ReadTimeoutSeconds: 900, ExtensionPort: -1, Language: "id", RowDensity: "compact"}.Normalize(root)
	if low.MaxConnections != 1 || low.MaxConcurrentDownloads != 10 || low.SpeedLimitMBps != 0.1 || low.RetryCount != 20 ||
		low.ReadTimeoutSeconds != 300 || low.ExtensionPort != 0 || low.Language != "id" || low.RowDensity != "compact" {
		t.Fatalf("normalized %+v", low)
	}
	if clampFloat(math.NaN(), 0.1, 1000) != 0.1 {
		t.Fatal("NaN clamp")
	}
}

func TestLimits(t *testing.T) {
	s := Defaults(testRoot(t))
	if s.Limits().SpeedLimitBytesPerSec != 0 {
		t.Fatal("limit disabled")
	}
	s.SpeedLimitEnabled, s.SpeedLimitMBps = true, 2.5
	l := s.Limits()
	if l.SpeedLimitBytesPerSec != 2_500_000 || l.ReadTimeout != 30*time.Second || l.MaxConnections != 8 {
		t.Fatalf("limits %+v", l)
	}
}

func TestStoreCreatesDefaultsFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	root := testRoot(t)
	s := NewStore(path, root, quietLogger())
	got, err := s.Load()
	if err != nil || got != Defaults(root) {
		t.Fatalf("load %+v %v", got, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("defaults not written")
	}
	if s.DefaultRoot() != root || s.Get() != got {
		t.Fatal("accessors")
	}
}

func TestStorePreservesUnknownKeysAndWritesBackClamped(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	root := testRoot(t)
	_ = os.WriteFile(path, []byte(`{"version":1,"maxConnections":500,"language":"id","futureFeature":{"a":1},"retryCount":"bad"}`), 0o600)
	s := NewStore(path, root, quietLogger())
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.MaxConnections != 32 || got.Language != "id" || got.RetryCount != 5 {
		t.Fatalf("loaded %+v", got)
	}
	raw := readRaw(t, path)
	if string(raw["futureFeature"]) != `{"a":1}` || string(raw["maxConnections"]) != "32" {
		t.Fatalf("written back %s", raw)
	}
	got.CloseToTray = false
	saved, err := s.Save(got)
	if err != nil || saved.CloseToTray {
		t.Fatal("save")
	}
	raw = readRaw(t, path)
	if string(raw["futureFeature"]) != `{"a":1}` || string(raw["closeToTray"]) != "false" || string(raw["version"]) != "1" {
		t.Fatalf("after save %s", raw)
	}
}

func readRaw(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	for k, v := range raw {
		var compact bytes.Buffer
		_ = json.Compact(&compact, v)
		raw[k] = compact.Bytes()
	}
	return raw
}

func TestStoreMigratesUnversionedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(path, []byte(`{"language":"id"}`), 0o600)
	s := NewStore(path, testRoot(t), quietLogger())
	if got, _ := s.Load(); got.Language != "id" {
		t.Fatal("migrated value lost")
	}
	if string(readRaw(t, path)["version"]) != "1" {
		t.Fatal("version not written")
	}
}

func TestStoreHandlesCorruptAndNewerFiles(t *testing.T) {
	root := testRoot(t)
	path := filepath.Join(t.TempDir(), "settings.json")
	_ = os.WriteFile(path, []byte(`{broken`), 0o600)
	s := NewStore(path, root, quietLogger())
	if got, err := s.Load(); err != nil || got != Defaults(root) {
		t.Fatalf("corrupt: %+v %v", got, err)
	}
	_ = os.WriteFile(path, []byte(`{"version":9,"language":"id","newThing":true}`), 0o600)
	if got, _ := s.Load(); got.Language != "en" {
		t.Fatal("newer file must not be interpreted")
	}
	if string(readRaw(t, path)["newThing"]) != "true" {
		t.Fatal("newer file must not be overwritten on load")
	}
}

func TestStoreReadError(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, testRoot(t), quietLogger())
	if _, err := s.Load(); err == nil {
		t.Fatal("reading a directory must fail")
	}
}
