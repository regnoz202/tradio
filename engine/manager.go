package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/regnoz202/tradio/engine/clock"
)

type Config struct {
	Client           *http.Client
	Clock            clock.Clock
	Store            StateStore
	History          HistoryStore
	Files            FileOpener
	Limits           Limits
	Logger           *slog.Logger
	UserAgent        string
	FreeSpace        func(dir string) (int64, error)
	ResumeOnStart    bool
	PersistInterval  time.Duration
	ProgressInterval time.Duration
	CancelTimeout    time.Duration
	Random           func() float64
}

type Manager struct {
	env              *environment
	bus              *eventBus
	mu               sync.Mutex
	downloads        map[DownloadID]*download
	ctx              context.Context
	stop             context.CancelFunc
	wg               sync.WaitGroup
	closed           bool
	relocating       bool
	progressInterval time.Duration
	cancelTimeout    time.Duration
	progressStop     chan struct{}
	progressDone     chan struct{}
}

func NewManager(cfg Config) (*Manager, error) {
	cfg = withDefaults(cfg)
	env := &environment{
		req:             requester{client: cfg.Client, userAgent: cfg.UserAgent, clock: cfg.Clock},
		clock:           cfg.Clock,
		store:           cfg.Store,
		history:         cfg.History,
		files:           cfg.Files,
		limiter:         NewLimiter(cfg.Clock, 0),
		logger:          cfg.Logger,
		freeSpace:       cfg.FreeSpace,
		random:          cfg.Random,
		persistInterval: cfg.PersistInterval,
	}
	ctx, stop := context.WithCancel(context.Background())
	m := &Manager{
		env: env, bus: newEventBus(), downloads: make(map[DownloadID]*download),
		ctx: ctx, stop: stop, progressInterval: cfg.ProgressInterval, cancelTimeout: cfg.CancelTimeout,
		progressStop: make(chan struct{}), progressDone: make(chan struct{}),
	}
	env.statusChanged = m.publishStatus
	m.applyLimits(cfg.Limits)
	if err := m.restore(cfg.ResumeOnStart); err != nil {
		stop()
		return nil, err
	}
	go m.progressLoop()
	m.mu.Lock()
	m.scheduleLocked()
	m.mu.Unlock()
	return m, nil
}

func withDefaults(cfg Config) Config {
	if cfg.Client == nil {
		cfg.Client = NewHTTPClient()
	}
	if cfg.Clock == nil {
		cfg.Clock = clock.Real()
	}
	if cfg.Store == nil {
		cfg.Store = memoryStore{}
	}
	if cfg.History == nil {
		cfg.History = memoryStore{}
	}
	if cfg.Files == nil {
		cfg.Files = OSFileOpener{}
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.Random == nil {
		cfg.Random = defaultRandom
	}
	if cfg.PersistInterval <= 0 {
		cfg.PersistInterval = time.Second
	}
	if cfg.ProgressInterval <= 0 {
		cfg.ProgressInterval = 100 * time.Millisecond
	}
	if cfg.CancelTimeout <= 0 {
		cfg.CancelTimeout = 5 * time.Second
	}
	if cfg.Limits == (Limits{}) {
		cfg.Limits = DefaultLimits()
	}
	return cfg
}

func (m *Manager) applyLimits(l Limits) {
	l = l.normalized()
	m.env.limits.Store(&l)
	m.env.limiter.SetRate(l.SpeedLimitBytesPerSec)
}

func (m *Manager) UpdateLimits(l Limits) {
	m.applyLimits(l)
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scheduleLocked()
}

func (m *Manager) Subscribe() (<-chan Event, func()) {
	return m.bus.subscribe()
}

func (m *Manager) restore(resumeOnStart bool) error {
	saved, err := m.env.store.LoadAll()
	if err != nil {
		return fmt.Errorf("load saved downloads: %w", err)
	}
	for _, s := range saved {
		d := m.restoreOne(s)
		d.status = restoredStatus(d.status, resumeOnStart)
		m.downloads[d.id] = d
	}
	history, err := m.env.history.Load()
	if err != nil {
		return fmt.Errorf("load history: %w", err)
	}
	for _, h := range history {
		h.Status = StatusCompleted
		d, err := restoreDownload(m.env, h)
		if err != nil {
			m.env.logger.Warn("restore history entry", "id", h.ID, "error", err)
			continue
		}
		m.downloads[d.id] = d
	}
	return nil
}

func (m *Manager) restoreOne(s SavedDownload) *download {
	if !s.Corrupt {
		d, err := restoreDownload(m.env, s)
		if err == nil {
			return d
		}
		m.env.logger.Warn("restore download", "id", s.ID, "error", err)
	}
	return &download{
		env: m.env, id: s.ID, status: StatusFailed, errorCode: CodeStateCorrupt, corrupt: true,
		fileName: s.FileName, url: s.URL, directory: s.Directory, size: -1, addedAt: s.AddedAt,
	}
}

func restoredStatus(status Status, resumeOnStart bool) Status {
	switch status {
	case StatusProbing, StatusDownloading:
		if resumeOnStart {
			return StatusQueued
		}
		return StatusPaused
	case StatusQueued, StatusPaused, StatusFailed:
		return status
	default:
		return StatusPaused
	}
}

func newDownloadID() DownloadID {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return DownloadID(hex.EncodeToString(b[:]))
}

func ValidateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return newError(CodeInvalidURL, fmt.Errorf("parse url: %w", err))
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return newError(CodeInvalidURL, fmt.Errorf("unsupported url %q", u.Redacted()))
	}
	return nil
}

func (m *Manager) Probe(ctx context.Context, rawURL string, headers http.Header) (ProbeResult, error) {
	if err := ValidateURL(rawURL); err != nil {
		return ProbeResult{}, err
	}
	return m.env.probeWithRetry(ctx, strings.TrimSpace(rawURL), headers, 1)
}

func (m *Manager) List() []Snapshot {
	m.mu.Lock()
	downloads := make([]*download, 0, len(m.downloads))
	for _, d := range m.downloads {
		downloads = append(downloads, d)
	}
	m.mu.Unlock()
	now := m.env.clock.Now()
	out := make([]Snapshot, 0, len(downloads))
	for _, d := range downloads {
		out = append(out, d.snapshot(now))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AddedAt.Before(out[j].AddedAt) })
	return out
}

func (m *Manager) Get(id DownloadID) (Snapshot, bool) {
	m.mu.Lock()
	d, ok := m.downloads[id]
	m.mu.Unlock()
	if !ok {
		return Snapshot{}, false
	}
	return d.snapshot(m.env.clock.Now()), true
}

func (m *Manager) publishStatus(d *download) {
	m.bus.publish(Event{Kind: EventStatusChanged, ID: d.id, Download: d.snapshot(m.env.clock.Now())})
}

func (m *Manager) progressLoop() {
	defer close(m.progressDone)
	ticker := time.NewTicker(m.progressInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			if snaps := m.runningSnapshots(); len(snaps) > 0 {
				m.bus.publish(Event{Kind: EventProgress, Progress: snaps})
			}
		case <-m.progressStop:
			return
		}
	}
}

func (m *Manager) runningSnapshots() []Snapshot {
	m.mu.Lock()
	var running []*download
	for _, d := range m.downloads {
		if d.statusValue().Running() {
			running = append(running, d)
		}
	}
	m.mu.Unlock()
	now := m.env.clock.Now()
	out := make([]Snapshot, 0, len(running))
	for _, d := range running {
		out = append(out, d.snapshot(now))
	}
	return out
}

func (d *download) statusValue() Status {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.status
}

func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	m.mu.Unlock()
	m.stop()
	waited := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(waited)
	}()
	var err error
	select {
	case <-waited:
	case <-ctx.Done():
		err = fmt.Errorf("wait for downloads to stop: %w", ctx.Err())
	}
	close(m.progressStop)
	<-m.progressDone
	m.bus.closeAll()
	return err
}
