package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/internal/capture"
	"github.com/regnoz202/tradio/internal/settings"
)

type Core struct {
	manager  *engine.Manager
	settings *settings.Store
	platform Platform
	logger   *slog.Logger
	version  string
	watcher  *capture.Watcher

	mu            sync.Mutex
	pending       *ClipboardPromptDTO
	cancel        context.CancelFunc
	done          chan struct{}
	stopped       bool
	settingsHooks []func(settings.Settings)
}

type CoreConfig struct {
	Manager  *engine.Manager
	Settings *settings.Store
	Platform Platform
	Logger   *slog.Logger
	Version  string
}

func NewCore(cfg CoreConfig) *Core {
	c := &Core{manager: cfg.Manager, settings: cfg.Settings, platform: cfg.Platform, logger: cfg.Logger, version: cfg.Version}
	c.watcher = capture.NewWatcher(cfg.Platform.ClipboardText, func() bool { return c.settings.Get().ClipboardDetection }, c.onClipboardLink)
	return c
}

func (c *Core) Manager() *engine.Manager { return c.manager }

func (c *Core) Settings() settings.Settings { return c.settings.Get() }

func (c *Core) Logger() *slog.Logger { return c.logger }

func (c *Core) OnSettingsChanged(hook func(settings.Settings)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.settingsHooks = append(c.settingsHooks, hook)
}

func (c *Core) Start(watchClipboard bool) {
	ctx, cancel := context.WithCancel(context.Background())
	events, unsubscribe := c.manager.Subscribe()
	c.mu.Lock()
	c.cancel, c.done = cancel, make(chan struct{})
	c.mu.Unlock()
	go func() {
		defer close(c.done)
		defer unsubscribe()
		c.forward(ctx, events)
	}()
	if watchClipboard {
		go c.watcher.Run(ctx)
	}
}

func (c *Core) Stop(ctx context.Context) error {
	c.mu.Lock()
	if c.stopped {
		c.mu.Unlock()
		return nil
	}
	c.stopped = true
	cancel, done := c.cancel, c.done
	c.mu.Unlock()
	err := c.manager.Shutdown(ctx)
	if cancel != nil {
		cancel()
		<-done
	}
	return err
}

func (c *Core) forward(ctx context.Context, events <-chan engine.Event) {
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-events:
			if !ok {
				return
			}
			c.handleEvent(e)
		}
	}
}

func (c *Core) handleEvent(e engine.Event) {
	switch e.Kind {
	case engine.EventProgress:
		c.platform.Emit(EventProgress, toDownloadDTOs(e.Progress))
	case engine.EventAdded:
		c.platform.Emit(EventAdded, toDownloadDTO(e.Download))
	case engine.EventStatusChanged:
		c.platform.Emit(EventStatus, toDownloadDTO(e.Download))
	case engine.EventCompleted:
		c.platform.Emit(EventCompleted, toDownloadDTO(e.Download))
		c.afterCompletion(e.Download)
	case engine.EventFailed:
		c.platform.Emit(EventFailed, toDownloadDTO(e.Download))
	case engine.EventRemoved:
		c.platform.Emit(EventRemoved, string(e.ID))
	}
}

func (c *Core) afterCompletion(s engine.Snapshot) {
	current := c.settings.Get()
	if current.NotifyOnComplete {
		c.platform.Notify(Notification{Title: TextFor(current.Language).DownloadFinished, Body: s.FileName})
	}
	if s.OpenFolderWhenDone {
		if err := c.platform.RevealPath(filepath.Join(s.Directory, s.FileName)); err != nil {
			c.logger.Warn("reveal completed download", "error", err)
		}
	}
}

func (c *Core) onClipboardLink(link string) {
	prompt := ClipboardPromptDTO{URL: link, FileName: fileNameHint(link), Host: hostOf(link)}
	if c.findActive(link) != "" {
		return
	}
	if c.platform.WindowOpen() {
		c.platform.Emit(EventClipboardURL, prompt)
		return
	}
	c.mu.Lock()
	c.pending = &prompt
	c.mu.Unlock()
	t := TextFor(c.settings.Get().Language)
	c.platform.Notify(Notification{Title: t.ClipboardTitle, Body: fmt.Sprintf(t.ClipboardBody, prompt.FileName)})
}

func (c *Core) takePendingPrompt() *ClipboardPromptDTO {
	c.mu.Lock()
	defer c.mu.Unlock()
	p := c.pending
	c.pending = nil
	return p
}

func (c *Core) findActive(rawURL string) string {
	for _, s := range c.manager.List() {
		if s.URL == rawURL && s.Status != engine.StatusCompleted && s.Status != engine.StatusFailed {
			return string(s.ID)
		}
	}
	return ""
}

func (c *Core) defaultDestination() (string, bool) {
	current := c.settings.Get()
	return current.DownloadRoot, current.SortIntoCategoryFolders
}

func (c *Core) buildRequest(dto AddDTO, headers http.Header) engine.AddRequest {
	req := engine.AddRequest{
		URL: strings.TrimSpace(dto.URL), Headers: headers, FileName: strings.TrimSpace(dto.FileName),
		MaxConnections: dto.Connections, OpenFolderWhenDone: dto.OpenFolderWhenDone, StartImmediately: dto.StartNow,
	}
	if category, ok := engine.ParseCategory(dto.Category); ok {
		req.Category = category
	}
	if dto.Directory != "" {
		req.Directory = filepath.Clean(dto.Directory)
		return req
	}
	req.Directory, req.CategoryFolders = c.defaultDestination()
	return req
}

type AddResultDTO struct {
	URL       string `json:"url"`
	ID        string `json:"id"`
	Duplicate bool   `json:"duplicate"`
	ErrorCode string `json:"errorCode"`
}

func (c *Core) AddURLs(urls []string, headers http.Header) []AddResultDTO {
	results := make([]AddResultDTO, 0, len(urls))
	single := len(urls) == 1
	for _, raw := range urls {
		raw = strings.TrimSpace(raw)
		if existing := c.findActive(raw); existing != "" {
			results = append(results, AddResultDTO{URL: raw, ID: existing, Duplicate: true})
			continue
		}
		id, err := c.manager.Add(context.Background(), c.buildRequest(AddDTO{URL: raw, StartNow: single}, headers))
		results = append(results, AddResultDTO{URL: raw, ID: string(id), ErrorCode: errorKey(err)})
	}
	return results
}

func (c *Core) addURLsWithName(rawURL, fileName string, headers http.Header) AddResultDTO {
	dto := AddDTO{URL: rawURL, FileName: fileName, StartNow: true}
	id, err := c.manager.Add(context.Background(), c.buildRequest(dto, headers))
	return AddResultDTO{URL: rawURL, ID: string(id), ErrorCode: errorKey(err)}
}

func errorKey(err error) string {
	if err == nil {
		return ""
	}
	return string(engine.CodeOf(err))
}

func (c *Core) applySettings(next settings.Settings) (settings.Settings, error) {
	previous := c.settings.Get()
	saved, err := c.settings.Save(next)
	if err != nil {
		return previous, fmt.Errorf("save settings: %w", err)
	}
	c.manager.UpdateLimits(saved.Limits())
	if saved.LaunchAtLogin != previous.LaunchAtLogin {
		if err := c.platform.SetAutostart(saved.LaunchAtLogin); err != nil {
			c.logger.Warn("update launch at login", "error", err)
		}
	}
	c.platform.Emit(EventSettings, saved)
	c.mu.Lock()
	hooks := append([]func(settings.Settings){}, c.settingsHooks...)
	c.mu.Unlock()
	for _, hook := range hooks {
		hook(saved)
	}
	return saved, nil
}

func ShutdownContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}
