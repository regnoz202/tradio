package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/regnoz202/tradio/engine"
)

func TestParseUserDirs(t *testing.T) {
	home := "/home/ana"
	fixture := `# This file is written by xdg-user-dirs-update
XDG_DESKTOP_DIR="$HOME/Desktop"
XDG_DOWNLOAD_DIR="$HOME/Unduhan"
XDG_MUSIC_DIR="$HOME/Music"
`
	got, ok := ParseUserDirs(fixture, home)
	if !ok || filepath.ToSlash(got) != "/home/ana/Unduhan" {
		t.Fatalf("got %q %v", got, ok)
	}
	cases := map[string]string{
		`XDG_DOWNLOAD_DIR="${HOME}/dl"`:      "/home/ana/dl",
		`XDG_DOWNLOAD_DIR="/mnt/data/dl"`:    "/mnt/data/dl",
		"  XDG_DOWNLOAD_DIR = \"$HOME/x\"  ": "/home/ana/x",
	}
	for in, want := range cases {
		got, ok := ParseUserDirs(in, home)
		if !ok || filepath.ToSlash(got) != want {
			t.Fatalf("%q: got %q", in, got)
		}
	}
	for _, in := range []string{"", "# XDG_DOWNLOAD_DIR=\"$HOME/x\"", `XDG_DOWNLOAD_DIR="relative/path"`, `XDG_DOWNLOAD_DIR=""`} {
		if _, ok := ParseUserDirs(in, home); ok {
			t.Fatalf("%q accepted", in)
		}
	}
}

func TestXDGDownloadDirFallback(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)
	home := t.TempDir()
	if got := xdgDownloadDir(home); got != filepath.Join(home, "Downloads") {
		t.Fatalf("fallback %q", got)
	}
	_ = os.WriteFile(filepath.Join(configHome, "user-dirs.dirs"), []byte(`XDG_DOWNLOAD_DIR="$HOME/Unduhan"`), 0o600)
	if got := xdgDownloadDir(home); filepath.ToSlash(got) != filepath.ToSlash(filepath.Join(home, "Unduhan")) && runtime.GOOS != "windows" {
		t.Fatalf("from file %q", got)
	}
}

func TestDefaultDownloadRoot(t *testing.T) {
	root := DefaultDownloadRoot()
	if !strings.HasSuffix(root, DownloadsSubdir) || !filepath.IsAbs(root) {
		t.Fatalf("root %q", root)
	}
	if CategoryDir(root, engine.CategoryVideo) != filepath.Join(root, "Video") {
		t.Fatal("category dir")
	}
}

func TestLayout(t *testing.T) {
	l, err := DefaultLayout()
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(l.ConfigDir) != AppDirName {
		t.Fatalf("config dir %q", l.ConfigDir)
	}
	for _, p := range []string{l.SettingsFile(), l.DownloadsDir(), l.HistoryFile(), l.PairingFile(), l.LogsDir()} {
		if !strings.HasPrefix(p, l.ConfigDir) {
			t.Fatalf("%q outside config dir", p)
		}
	}
}

func TestFreeSpace(t *testing.T) {
	free, err := FreeSpace(t.TempDir())
	if err != nil || free <= 0 {
		t.Fatalf("free %d err %v", free, err)
	}
	if _, err := FreeSpace(filepath.Join(t.TempDir(), "missing", "dir")); err == nil {
		t.Fatal("expected error for missing dir")
	}
}

func TestEnsureWritableDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "b")
	if err := EnsureWritableDir(dir); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal("probe file left")
	}
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, nil, 0o600)
	if err := EnsureWritableDir(filepath.Join(blocker, "x")); err == nil {
		t.Fatal("expected error")
	}
}

func TestExistingAncestor(t *testing.T) {
	base := filepath.Clean(t.TempDir())
	missing := filepath.Join(base, "Tradio Downloads", "Video")
	if got := ExistingAncestor(missing); got != base {
		t.Fatalf("got %q, want %q", got, base)
	}
	if got := ExistingAncestor(base); got != base {
		t.Fatalf("existing folder: got %q", got)
	}
	file := filepath.Join(base, "file.txt")
	_ = os.WriteFile(file, nil, 0o600)
	if got := ExistingAncestor(filepath.Join(file, "x")); got != base {
		t.Fatalf("file parent: got %q", got)
	}
	if got := ExistingAncestor(""); got != "" {
		t.Fatalf("empty: got %q", got)
	}
}
