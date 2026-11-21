package shell

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/internal/app"
	"github.com/regnoz202/tradio/internal/capture"
	"github.com/regnoz202/tradio/internal/logging"
	"github.com/regnoz202/tradio/internal/paths"
	"github.com/regnoz202/tradio/internal/settings"
	"github.com/regnoz202/tradio/internal/store"
)

const (
	backgroundFlag = "--background"
	uniqueID       = "io.tradio.app"
)

type RunOptions struct {
	Assets       fs.FS
	Args         []string
	Version      string
	AppIcon      []byte
	TrayIcon     []byte
	TrayTemplate []byte
}

type runtimeParts struct {
	layout   paths.Layout
	logger   *slog.Logger
	logClose io.Closer
	settings *settings.Store
	manager  *engine.Manager
}

func Run(opts RunOptions) error {
	parts, err := buildRuntime(opts.Version)
	if err != nil {
		return err
	}
	defer func() { _ = parts.logClose.Close() }()
	registerEvents()
	notifier := notifications.New()
	desktop := newDesktop(notifier, parts.logger, opts.TrayIcon, opts.TrayTemplate)
	core := app.NewCore(app.CoreConfig{Manager: parts.manager, Settings: parts.settings, Platform: desktop, Logger: parts.logger, Version: opts.Version})
	desktop.core = core
	bridge, err := app.StartBridge(core, parts.layout.PairingFile())
	if err != nil {
		parts.logger.Warn("browser extension endpoint disabled", "error", err)
	}
	wailsApp := application.New(appOptions(opts, core, desktop, notifier, bridge))
	desktop.app = wailsApp
	wireEvents(wailsApp, opts.Args, core, desktop, bridge)
	if err := wailsApp.Run(); err != nil {
		return fmt.Errorf("run application: %w", err)
	}
	return nil
}

func wireEvents(a *application.App, args []string, core *app.Core, desktop *Desktop, bridge *app.BridgeRunner) {
	core.OnSettingsChanged(func(s settings.Settings) {
		desktop.rebuildTrayMenu(s.Language)
		bridge.Apply(s)
	})
	a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		desktop.setupTray()
		core.Start(true)
		bridge.Apply(core.Settings())
		if !slices.Contains(args, backgroundFlag) {
			desktop.ShowWindow()
		}
		core.AddURLs(capture.ParseURLs(joinArgs(args)), nil)
	})
	a.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { desktop.ShowWindow() })
}

func buildRuntime(version string) (runtimeParts, error) {
	layout, err := paths.DefaultLayout()
	if err != nil {
		return runtimeParts{}, err
	}
	writer, err := logging.NewRotatingWriter(layout.LogsDir())
	if err != nil {
		return runtimeParts{}, err
	}
	logger := logging.New(writer, slog.LevelInfo)
	settingsStore := settings.NewStore(layout.SettingsFile(), paths.DefaultDownloadRoot(), logger)
	current, err := settingsStore.Load()
	if err != nil {
		logger.Warn("load settings", "error", err)
	}
	manager, err := engine.NewManager(engine.Config{
		Store:         store.NewDownloadStore(layout.DownloadsDir(), logger),
		History:       store.NewHistoryStore(layout.HistoryFile(), logger),
		Limits:        current.Limits(),
		Logger:        logger,
		UserAgent:     "Tradio/" + version,
		FreeSpace:     paths.FreeSpace,
		ResumeOnStart: current.ResumeOnStart,
	})
	if err != nil {
		_ = writer.Close()
		return runtimeParts{}, fmt.Errorf("start download manager: %w", err)
	}
	return runtimeParts{layout: layout, logger: logger, logClose: writer, settings: settingsStore, manager: manager}, nil
}

func appOptions(opts RunOptions, core *app.Core, desktop *Desktop, notifier *notifications.NotificationService, bridge *app.BridgeRunner) application.Options {
	var pairing app.PairingProvider
	if bridge != nil {
		pairing = bridge
	}
	return application.Options{
		Name:        "Tradio",
		Description: "Fast, open source download manager",
		Icon:        opts.AppIcon,
		Services: []application.Service{
			application.NewService(app.NewDownloadService(core)),
			application.NewService(app.NewSettingsService(core, pairing)),
			application.NewService(app.NewSystemService(core)),
			application.NewService(notifier),
		},
		Assets:  application.AssetOptions{Handler: application.AssetFileServerFS(opts.Assets)},
		Mac:     application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: false},
		Windows: application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		Linux:   application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ProgramName: "tradio"},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: uniqueID,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				desktop.ShowWindow()
				core.AddURLs(capture.ParseURLs(joinArgs(data.Args)), nil)
			},
		},
		OnShutdown: func() { shutdown(core, bridge) },
	}
}

func shutdown(core *app.Core, bridge *app.BridgeRunner) {
	ctx, cancel := app.ShutdownContext()
	defer cancel()
	bridge.Stop(ctx)
	if err := core.Stop(ctx); err != nil && err != context.Canceled {
		core.Logger().Warn("stop downloads", "error", err)
	}
}

func joinArgs(args []string) string {
	return strings.Join(args, "\n")
}

func registerEvents() {
	application.RegisterEvent[[]app.DownloadDTO](app.EventProgress)
	application.RegisterEvent[app.DownloadDTO](app.EventAdded)
	application.RegisterEvent[app.DownloadDTO](app.EventStatus)
	application.RegisterEvent[app.DownloadDTO](app.EventCompleted)
	application.RegisterEvent[app.DownloadDTO](app.EventFailed)
	application.RegisterEvent[string](app.EventRemoved)
	application.RegisterEvent[app.ClipboardPromptDTO](app.EventClipboardURL)
	application.RegisterEvent[settings.Settings](app.EventSettings)
	application.RegisterEvent[string](app.EventFocusDownload)
	application.RegisterEvent[bool](app.EventOpenAddURL)
}
