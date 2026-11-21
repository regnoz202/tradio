package shell

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/internal/app"
)

type Desktop struct {
	app           *application.App
	notifier      *notifications.NotificationService
	logger        *slog.Logger
	core          *app.Core
	trayIcon      []byte
	trayTemplate  []byte
	mu            sync.Mutex
	window        *application.WebviewWindow
	tray          *application.SystemTray
	openAddURL    bool
	notifyAllowed bool
}

func newDesktop(notifier *notifications.NotificationService, logger *slog.Logger, trayIcon, trayTemplate []byte) *Desktop {
	return &Desktop{notifier: notifier, logger: logger, trayIcon: trayIcon, trayTemplate: trayTemplate}
}

func (d *Desktop) Emit(name string, data any) {
	if d.app != nil {
		d.app.Event.Emit(name, data)
	}
}

func (d *Desktop) ClipboardText() (string, bool) {
	if d.app == nil {
		return "", false
	}
	return d.app.Clipboard.Text()
}

func (d *Desktop) ChooseFolder(title, start string) (string, error) {
	dialog := d.app.Dialog.OpenFile().
		CanChooseDirectories(true).CanChooseFiles(false).CanCreateDirectories(true).
		SetTitle(title).SetDirectory(start)
	if w := d.currentWindow(); w != nil {
		dialog.AttachToWindow(w)
	}
	folder, err := dialog.PromptForSingleSelection()
	if isDialogCancel(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("choose folder: %w", err)
	}
	return folder, nil
}

func isDialogCancel(err error) bool {
	return err != nil && strings.Contains(err.Error(), "cancelled by user")
}

func (d *Desktop) OpenPath(path string) error {
	if err := d.app.Browser.OpenFile(path); err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	return nil
}

func (d *Desktop) RevealPath(path string) error { return revealInFileManager(path) }

func (d *Desktop) Notify(n app.Notification) {
	if d.notifier == nil {
		return
	}
	if runtime.GOOS == "darwin" && !d.authorizeNotifications() {
		return
	}
	var id [8]byte
	_, _ = rand.Read(id[:])
	err := d.notifier.SendNotification(notifications.NotificationOptions{ID: hex.EncodeToString(id[:]), Title: n.Title, Body: n.Body})
	if err != nil {
		d.logger.Warn("send notification", "error", err)
	}
}

func (d *Desktop) authorizeNotifications() bool {
	d.mu.Lock()
	allowed := d.notifyAllowed
	d.mu.Unlock()
	if allowed {
		return true
	}
	granted, err := d.notifier.RequestNotificationAuthorization()
	if err != nil || !granted {
		return false
	}
	d.mu.Lock()
	d.notifyAllowed = true
	d.mu.Unlock()
	return true
}

func (d *Desktop) SetAutostart(enabled bool) error {
	if enabled {
		return d.app.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{backgroundFlag}})
	}
	return d.app.Autostart.Disable()
}

func (d *Desktop) Quit() { d.app.Quit() }

func (d *Desktop) WindowOpen() bool { return d.currentWindow() != nil }

func (d *Desktop) currentWindow() *application.WebviewWindow {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.window
}

func (d *Desktop) ShowWindow() {
	if w := d.currentWindow(); w != nil {
		w.UnMinimise()
		w.Show()
		w.Focus()
		return
	}
	w := d.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Tradio",
		Width:            1280,
		Height:           800,
		MinWidth:         960,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(0x11, 0x12, 0x14),
		URL:              "/",
		Windows:          application.WindowsWindow{Theme: application.Dark},
		Mac:              application.MacWindow{Appearance: application.NSAppearanceNameDarkAqua},
	})
	d.mu.Lock()
	d.window = w
	d.mu.Unlock()
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { d.onWindowClosed(w) })
}

func (d *Desktop) onWindowClosed(w *application.WebviewWindow) {
	d.mu.Lock()
	if d.window == w {
		d.window = nil
	}
	d.mu.Unlock()
	if !d.core.Settings().CloseToTray {
		d.app.Quit()
	}
}

func (d *Desktop) requestAddURL() {
	opened := d.WindowOpen()
	d.mu.Lock()
	d.openAddURL = !opened
	d.mu.Unlock()
	d.ShowWindow()
	if opened {
		d.Emit(app.EventOpenAddURL, true)
	}
}

func (d *Desktop) TakeOpenAddURL() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	pending := d.openAddURL
	d.openAddURL = false
	return pending
}

func (d *Desktop) setupTray() {
	tray := d.app.SystemTray.New()
	if runtime.GOOS == "darwin" && len(d.trayTemplate) > 0 {
		tray.SetTemplateIcon(d.trayTemplate)
	} else if len(d.trayIcon) > 0 {
		tray.SetIcon(d.trayIcon)
	}
	tray.OnClick(d.ShowWindow)
	d.mu.Lock()
	d.tray = tray
	d.mu.Unlock()
	d.rebuildTrayMenu(d.core.Settings().Language)
	go d.updateTooltipLoop()
}

func (d *Desktop) rebuildTrayMenu(language string) {
	t := app.TextFor(language)
	menu := d.app.NewMenu()
	menu.Add(t.ShowTradio).OnClick(func(*application.Context) { d.ShowWindow() })
	menu.Add(t.AddURL).OnClick(func(*application.Context) { d.requestAddURL() })
	menu.AddSeparator()
	menu.Add(t.PauseAll).OnClick(func(*application.Context) { _ = d.core.Manager().PauseAll() })
	menu.Add(t.ResumeAll).OnClick(func(*application.Context) { _ = d.core.Manager().ResumeAll() })
	menu.AddSeparator()
	menu.Add(t.Quit).OnClick(func(*application.Context) { d.app.Quit() })
	d.mu.Lock()
	tray := d.tray
	d.mu.Unlock()
	if tray != nil {
		tray.SetMenu(menu)
	}
}

func (d *Desktop) updateTooltipLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		d.mu.Lock()
		tray := d.tray
		d.mu.Unlock()
		if tray == nil {
			return
		}
		tray.SetTooltip(trayTooltip(d.core.Manager().List(), d.core.Settings().Language))
	}
}

func trayTooltip(snaps []engine.Snapshot, language string) string {
	t := app.TextFor(language)
	active, speed := 0, 0.0
	for _, s := range snaps {
		if s.Status.Running() {
			active++
			speed += s.Speed
		}
	}
	if active == 0 {
		return t.TooltipIdle
	}
	return fmt.Sprintf(t.TooltipActive, formatSpeed(speed, language), active)
}

func formatSpeed(bytesPerSecond float64, language string) string {
	units := []string{"B/s", "kB/s", "MB/s", "GB/s"}
	value, unit := bytesPerSecond, 0
	for value >= 1000 && unit < len(units)-1 {
		value /= 1000
		unit++
	}
	text := fmt.Sprintf("%.1f %s", value, units[unit])
	if language == "id" {
		return replaceDecimal(text)
	}
	return text
}

func replaceDecimal(text string) string {
	out := []byte(text)
	for i, c := range out {
		if c == '.' {
			out[i] = ','
		}
	}
	return string(out)
}
