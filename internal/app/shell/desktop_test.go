package shell

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/internal/app"
	"github.com/regnoz202/tradio/internal/paths"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func isolateConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	return dir
}

func TestBuildRuntimeCreatesConfigFiles(t *testing.T) {
	dir := isolateConfigDir(t)
	parts, err := buildRuntime("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = parts.logClose.Close() }()
	ctx, cancel := app.ShutdownContext()
	defer cancel()
	defer func() { _ = parts.manager.Shutdown(ctx) }()
	if parts.layout.ConfigDir == "" || !filepath.IsAbs(parts.layout.ConfigDir) {
		t.Fatalf("layout %+v", parts.layout)
	}
	if _, err := os.Stat(parts.layout.SettingsFile()); err != nil {
		t.Fatalf("settings file not created under %s: %v", dir, err)
	}
	if parts.settings.Get().DownloadRoot != paths.DefaultDownloadRoot() {
		t.Fatal("default root")
	}
	desktop := newDesktop(nil, parts.logger, nil, nil)
	core := app.NewCore(app.CoreConfig{Manager: parts.manager, Settings: parts.settings, Platform: desktop, Logger: parts.logger, Version: "1.0.0"})
	desktop.core = core
	runner, err := app.StartBridge(core, parts.layout.PairingFile())
	if err != nil || runner.Token() == "" {
		t.Fatal("bridge runner")
	}
	opts := appOptions(RunOptions{Assets: os.DirFS(dir)}, core, desktop, nil, runner)
	if opts.Name != "Tradio" || len(opts.Services) != 4 || opts.SingleInstance.UniqueID != uniqueID || opts.OnShutdown == nil {
		t.Fatalf("options %+v", opts)
	}
	if !opts.Windows.DisableQuitOnLastWindowClosed || !opts.Linux.DisableQuitOnLastWindowClosed || opts.Mac.ApplicationShouldTerminateAfterLastWindowClosed {
		t.Fatal("app must keep running when the window closes")
	}
	noBridge := appOptions(RunOptions{Assets: os.DirFS(dir)}, core, desktop, nil, nil)
	if len(noBridge.Services) != 4 {
		t.Fatal("options without bridge")
	}
	opts.OnShutdown()
}

func TestBuildRuntimeFailsWithoutConfigDir(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPDATA", blocker)
	t.Setenv("XDG_CONFIG_HOME", blocker)
	t.Setenv("HOME", blocker)
	if _, err := buildRuntime("1.0.0"); err == nil {
		t.Fatal("expected error when the config dir cannot be created")
	}
}

func TestDesktopWithoutApp(t *testing.T) {
	d := newDesktop(nil, quietLogger(), []byte{1}, []byte{2})
	d.Emit("x", 1)
	if text, ok := d.ClipboardText(); ok || text != "" {
		t.Fatal("clipboard without app")
	}
	if d.WindowOpen() || d.TakeOpenAddURL() {
		t.Fatal("no window expected")
	}
	d.openAddURL = true
	if !d.TakeOpenAddURL() || d.TakeOpenAddURL() {
		t.Fatal("flag consumed once")
	}
	d.Notify(app.Notification{Title: "t"})
	registerEvents()
	if err := startCommand("tradio-command-that-does-not-exist"); err == nil {
		t.Fatal("missing command must fail")
	}
}

func TestTrayTooltipAndSpeed(t *testing.T) {
	snaps := []engine.Snapshot{
		{Status: engine.StatusDownloading, Speed: 11_800_000},
		{Status: engine.StatusProbing, Speed: 0},
		{Status: engine.StatusPaused, Speed: 5},
	}
	if got := trayTooltip(snaps, "en"); got != "Tradio — 11.8 MB/s, 2 active" {
		t.Fatalf("tooltip %q", got)
	}
	if got := trayTooltip(snaps, "id"); got != "Tradio — 11,8 MB/s, 2 aktif" {
		t.Fatalf("tooltip %q", got)
	}
	if got := trayTooltip(nil, "xx"); got != app.TextFor("en").TooltipIdle {
		t.Fatalf("idle %q", got)
	}
	if formatSpeed(500, "en") != "500.0 B/s" || formatSpeed(2e9, "en") != "2.0 GB/s" {
		t.Fatal("speed format")
	}
	if joinArgs([]string{"a", "b"}) != "a\nb" {
		t.Fatal("join args")
	}
}

func TestDialogCancelIsNotAnError(t *testing.T) {
	if !isDialogCancel(errors.New("cancelled by user")) || isDialogCancel(nil) || isDialogCancel(errors.New("boom")) {
		t.Fatal("cancel detection")
	}
}
