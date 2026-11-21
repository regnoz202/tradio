package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/engine/testutil"
	"github.com/regnoz202/tradio/internal/bridge"
	"github.com/regnoz202/tradio/internal/settings"
)

type emitted struct {
	name string
	data any
}

type fakePlatform struct {
	mu         sync.Mutex
	events     []emitted
	clipboard  string
	folder     string
	folderErr  error
	opened     []string
	revealed   []string
	notes      []Notification
	shown      int
	windowOpen bool
	autostart  []bool
	quit       bool
	addURLFlag bool
}

func (f *fakePlatform) Emit(name string, data any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, emitted{name, data})
}
func (f *fakePlatform) ClipboardText() (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clipboard, true
}
func (f *fakePlatform) ChooseFolder(string, string) (string, error) { return f.folder, f.folderErr }
func (f *fakePlatform) OpenPath(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opened = append(f.opened, p)
	return nil
}
func (f *fakePlatform) RevealPath(p string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revealed = append(f.revealed, p)
	return nil
}
func (f *fakePlatform) Notify(n Notification) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.notes = append(f.notes, n)
}
func (f *fakePlatform) ShowWindow() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shown++
}
func (f *fakePlatform) WindowOpen() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.windowOpen
}
func (f *fakePlatform) SetAutostart(enabled bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.autostart = append(f.autostart, enabled)
	return nil
}
func (f *fakePlatform) TakeOpenAddURL() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	v := f.addURLFlag
	f.addURLFlag = false
	return v
}
func (f *fakePlatform) Quit() { f.quit = true }

func (f *fakePlatform) eventNames() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	names := make([]string, len(f.events))
	for i, e := range f.events {
		names[i] = e.name
	}
	return names
}

func (f *fakePlatform) has(name string) bool {
	for _, n := range f.eventNames() {
		if n == name {
			return true
		}
	}
	return false
}

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type fixture struct {
	core     *Core
	platform *fakePlatform
	root     string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := filepath.Join(t.TempDir(), "Tradio Downloads")
	store := settings.NewStore(filepath.Join(t.TempDir(), "settings.json"), root, quietLogger())
	if _, err := store.Load(); err != nil {
		t.Fatal(err)
	}
	manager, err := engine.NewManager(engine.Config{Limits: store.Get().Limits(), ProgressInterval: 20 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	platform := &fakePlatform{windowOpen: true}
	core := NewCore(CoreConfig{Manager: manager, Settings: store, Platform: platform, Logger: quietLogger(), Version: "9.9.9"})
	core.Start(false)
	t.Cleanup(func() {
		ctx, cancel := ShutdownContext()
		defer cancel()
		_ = core.Stop(ctx)
	})
	return &fixture{core: core, platform: platform, root: root}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not met")
}

func rangedServer(t *testing.T, size int64) *testutil.Server {
	return testutil.NewServer(t, testutil.Options{Size: size, Seed: 7, SupportsRanges: true, SendContentLength: true, ETag: `"x"`, ContentType: "application/zip"})
}

func TestDownloadServiceLifecycle(t *testing.T) {
	f := newFixture(t)
	srv := rangedServer(t, 2<<20)
	svc := NewDownloadService(f.core)
	probe := svc.Probe(srv.FileURL())
	if probe.ErrorCode != "" || probe.Size != 2<<20 || !probe.Resumable || probe.Category != "Archives" || probe.FileName != "file.zip" {
		t.Fatalf("probe %+v", probe)
	}
	id, err := svc.Add(AddDTO{URL: srv.FileURL(), FileName: "bundle.zip", StartNow: true, OpenFolderWhenDone: true})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { d, _ := svc.Get(id); return d.Status == "completed" })
	d, _ := svc.Get(id)
	if d.Directory != filepath.Join(f.root, "Archives") || d.FileName != "bundle.zip" || d.Category != "Archives" || d.CompletedAt == "" {
		t.Fatalf("download %+v", d)
	}
	waitFor(t, func() bool { return f.platform.has(EventCompleted) })
	if len(f.platform.notes) != 1 || len(f.platform.revealed) != 1 {
		t.Fatalf("notes %v revealed %v", f.platform.notes, f.platform.revealed)
	}
	if err := svc.OpenFile(id); err != nil || len(f.platform.opened) != 1 {
		t.Fatal("open file")
	}
	if err := svc.RevealInFolder(id); err != nil || len(f.platform.revealed) != 2 {
		t.Fatal("reveal")
	}
	if len(svc.List()) != 1 {
		t.Fatal("list")
	}
	if err := svc.Cancel(id, false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.platform.has(EventRemoved) })
	for _, name := range []string{EventAdded, EventStatus} {
		if !f.platform.has(name) {
			t.Fatalf("missing event %s in %v", name, f.platform.eventNames())
		}
	}
}

func TestDownloadServiceErrors(t *testing.T) {
	f := newFixture(t)
	svc := NewDownloadService(f.core)
	if _, err := svc.Get("missing"); err == nil || err.Error() != "errors.not_found" {
		t.Fatalf("get: %v", err)
	}
	if _, err := svc.Add(AddDTO{URL: "ftp://x"}); err == nil || err.Error() != "errors.invalid_url" {
		t.Fatalf("add: %v", err)
	}
	for _, fn := range []func(string) error{svc.Start, svc.Pause, svc.Resume, svc.Retry, svc.RestartFromZero, svc.OpenFile, svc.RevealInFolder} {
		if err := fn("missing"); err == nil {
			t.Fatal("expected error")
		}
	}
	if err := svc.Cancel("missing", true); err == nil {
		t.Fatal("cancel missing")
	}
	if probe := svc.Probe("javascript:alert(1)"); probe.ErrorCode != "invalid_url" {
		t.Fatalf("probe %+v", probe)
	}
	if err := svc.PauseAll(); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResumeAll(); err != nil {
		t.Fatal(err)
	}
	if serviceError(nil) != nil || serviceError(engine.ErrInvalidTransition).Error() != "errors.invalid_action" {
		t.Fatal("service error mapping")
	}
}

func TestAddManyAndDuplicates(t *testing.T) {
	f := newFixture(t)
	slow := testutil.NewServer(t, testutil.Options{Size: 8 << 20, Seed: 3, SupportsRanges: true, SendContentLength: true, PerConnectionBytesPerSec: 128 << 10})
	svc := NewDownloadService(f.core)
	first := svc.AddMany([]string{slow.FileURL()})
	if len(first) != 1 || first[0].ID == "" || first[0].Duplicate {
		t.Fatalf("first %+v", first)
	}
	again := svc.AddMany([]string{slow.FileURL(), "notaurl"})
	if !again[0].Duplicate || again[0].ID != first[0].ID || again[1].ErrorCode != "invalid_url" {
		t.Fatalf("again %+v", again)
	}
	if err := svc.Pause(first[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Resume(first[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(first[0].ID); err == nil {
		t.Fatal("start on running should fail")
	}
	if err := svc.OpenFile(first[0].ID); err == nil {
		t.Fatal("open unfinished should fail")
	}
	if err := svc.RevealInFolder(first[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := svc.Cancel(first[0].ID, true); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsServiceAppliesChanges(t *testing.T) {
	f := newFixture(t)
	pairing := &fakePairing{token: "tok"}
	svc := NewSettingsService(f.core, pairing)
	var hooked settings.Settings
	f.core.OnSettingsChanged(func(s settings.Settings) { hooked = s })
	current := svc.Get()
	current.LaunchAtLogin = true
	current.MaxConnections = 100
	current.SpeedLimitEnabled = true
	current.SpeedLimitMBps = 2
	saved, err := svc.Save(current)
	if err != nil || saved.MaxConnections != 32 || hooked.MaxConnections != 32 {
		t.Fatalf("saved %+v err %v", saved, err)
	}
	if len(f.platform.autostart) != 1 || !f.platform.autostart[0] || !f.platform.has(EventSettings) {
		t.Fatal("autostart or event missing")
	}
	f.platform.folder = "/picked"
	if folder, err := svc.ChooseFolder(); err != nil || folder != "/picked" {
		t.Fatal("choose folder")
	}
	f.platform.folderErr = errors.New("boom")
	if _, err := svc.ChooseFolder(); err == nil || err.Error() != "errors.folder_picker" {
		t.Fatal("folder error")
	}
	if svc.DefaultDownloadRoot() != f.root || svc.PairingToken() != "tok" || !svc.ExtensionConnected() {
		t.Fatal("accessors")
	}
	if token, err := svc.ResetPairing(); err != nil || token != "new" {
		t.Fatal("reset")
	}
	pairing.err = errors.New("x")
	if _, err := svc.ResetPairing(); err == nil {
		t.Fatal("reset error")
	}
	empty := NewSettingsService(f.core, nil)
	if empty.PairingToken() != "" || empty.ExtensionConnected() {
		t.Fatal("no pairing")
	}
	if token, err := empty.ResetPairing(); err != nil || token != "" {
		t.Fatal("no pairing reset")
	}
}

type fakePairing struct {
	token string
	err   error
}

func (p *fakePairing) Token() string { return p.token }
func (p *fakePairing) Reset() (string, error) {
	if p.err != nil {
		return "", p.err
	}
	p.token = "new"
	return p.token, nil
}
func (p *fakePairing) Connected() bool { return true }

func TestSystemServiceAndClipboard(t *testing.T) {
	f := newFixture(t)
	svc := NewSystemService(f.core)
	f.platform.clipboard = "https://x.test/a.zip"
	if svc.ClipboardText() != "https://x.test/a.zip" || svc.AppVersion() != "9.9.9" {
		t.Fatal("system basics")
	}
	f.core.onClipboardLink("https://x.test/a.zip")
	if !f.platform.has(EventClipboardURL) {
		t.Fatal("prompt event missing")
	}
	f.platform.windowOpen = false
	f.core.onClipboardLink("https://x.test/b%20c.iso")
	if len(f.platform.notes) != 1 || !strings.Contains(f.platform.notes[0].Body, "b c.iso") {
		t.Fatalf("notes %+v", f.platform.notes)
	}
	pending := svc.PendingClipboardPrompt()
	if pending == nil || pending.FileName != "b c.iso" || pending.Host != "x.test" || svc.PendingClipboardPrompt() != nil {
		t.Fatalf("pending %+v", pending)
	}
	f.platform.addURLFlag = true
	if !svc.TakeOpenAddURL() || svc.TakeOpenAddURL() {
		t.Fatal("open add url flag")
	}
	svc.DismissClipboardURL("https://x.test/c.zip")
	svc.Quit()
	if !f.platform.quit {
		t.Fatal("quit")
	}
}

func TestBridgeRunnerAddsWithHeaders(t *testing.T) {
	f := newFixture(t)
	srv := rangedServer(t, 1<<20)
	pairingDir := t.TempDir()
	runner := newTestBridgeRunner(t, f.core, pairingDir)
	id, err := runner.add(bridgeRequest(srv.FileURL()))
	if err != nil || id == "" {
		t.Fatalf("add %v", err)
	}
	waitFor(t, func() bool {
		s, _ := f.core.manager.Get(engine.DownloadID(id))
		return s.Status == engine.StatusCompleted
	})
	req := srv.Requests()[0]
	if req.Header.Get("Cookie") != "a=b" || req.Header.Get("Referer") != "https://ref.test/" || req.Header.Get("User-Agent") != "UA/1" {
		t.Fatalf("headers %v", req.Header)
	}
	if _, err := runner.add(bridgeRequest("ftp://bad")); err == nil {
		t.Fatal("invalid url accepted")
	}
	current := f.core.settings.Get()
	current.ExtensionEnabled = true
	runner.Apply(current)
	waitFor(t, func() bool { return f.core.settings.Get().ExtensionPort != 0 })
	current = f.core.settings.Get()
	current.ExtensionEnabled = false
	runner.Apply(current)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	runner.Stop(ctx)
	if runner.Token() == "" || runner.Connected() {
		t.Fatal("token or connection state")
	}
	if tok, err := runner.Reset(); err != nil || tok == "" {
		t.Fatal("reset")
	}
	var nilRunner *BridgeRunner
	nilRunner.Apply(current)
	nilRunner.Stop(ctx)
}

func TestHelpers(t *testing.T) {
	if TextFor("xx").Quit != "Quit" || TextFor("id").Quit != "Keluar" {
		t.Fatal("native texts")
	}
	if fileNameHint("https://x.test/") != "x.test" || fileNameHint("::") != "" || hostOf("::") != "" {
		t.Fatal("hints")
	}
	if formatTime(time.Time{}) != "" {
		t.Fatal("zero time")
	}
}

func newTestBridgeRunner(t *testing.T, core *Core, dir string) *BridgeRunner {
	t.Helper()
	pairing, err := bridge.LoadPairing(filepath.Join(dir, "pairing.json"))
	if err != nil {
		t.Fatal(err)
	}
	r := newBridgeRunner(core, pairing)
	t.Cleanup(func() { r.Stop(context.Background()) })
	return r
}

func bridgeRequest(url string) bridge.Request {
	return bridge.Request{URL: url, Cookies: "a=b", Referrer: "https://ref.test/", UserAgent: "UA/1", FileName: "named.zip"}
}

type recordingPicker struct {
	*fakePlatform
	start string
}

func (r *recordingPicker) ChooseFolder(_ string, start string) (string, error) {
	r.start = start
	return "", nil
}

func TestChooseFolderStartsAtExistingFolder(t *testing.T) {
	f := newFixture(t)
	picker := &recordingPicker{fakePlatform: f.platform}
	f.core.platform = picker
	svc := NewSettingsService(f.core, nil)
	if _, err := svc.ChooseFolder(); err != nil {
		t.Fatal(err)
	}
	if picker.start != filepath.Dir(f.root) {
		t.Fatalf("picker started at %q, want existing parent %q", picker.start, filepath.Dir(f.root))
	}
}

func TestMoveDownloadsService(t *testing.T) {
	f := newFixture(t)
	srv := rangedServer(t, 1<<20)
	downloads := NewDownloadService(f.core)
	id, err := downloads.Add(AddDTO{URL: srv.FileURL(), StartNow: true})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { d, _ := downloads.Get(id); return d.Status == "completed" })
	svc := NewSettingsService(f.core, nil)
	newRoot := filepath.Join(t.TempDir(), "Moved")
	result, err := svc.MoveDownloads(f.root, newRoot)
	if err != nil || result.Moved != 1 || result.Failed != 0 {
		t.Fatalf("result %+v err %v", result, err)
	}
	d, _ := downloads.Get(id)
	if d.Directory != filepath.Join(newRoot, "Archives") {
		t.Fatalf("directory %s", d.Directory)
	}
	if _, err := svc.MoveDownloads("", newRoot); err == nil {
		t.Fatal("empty root must be rejected")
	}
	ctx, cancel := ShutdownContext()
	defer cancel()
	_ = f.core.Stop(ctx)
	if _, err := svc.MoveDownloads(newRoot, f.root); err == nil {
		t.Fatal("move after shutdown must fail")
	}
}
