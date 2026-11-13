package capture

import (
	"context"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/regnoz202/tradio/engine"
)

const PollInterval = time.Second

func NormalizeURL(text string) (string, bool) {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, " \t\r\n") {
		return "", false
	}
	u, err := url.Parse(text)
	if err != nil || u.Host == "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	u.Scheme = scheme
	return u.String(), true
}

func ParseURLs(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if u, ok := NormalizeURL(line); ok && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out
}

func IsDownloadLink(raw string, always []string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	for _, host := range always {
		if strings.EqualFold(u.Hostname(), host) {
			return true
		}
	}
	name, err := url.PathUnescape(path.Base(u.Path))
	if err != nil {
		name = path.Base(u.Path)
	}
	return engine.IsKnownDownloadExtension(name)
}

type Watcher struct {
	read     func() (string, bool)
	enabled  func() bool
	onLink   func(string)
	interval time.Duration
	mu       sync.Mutex
	last     string
	prompted map[string]bool
}

func NewWatcher(read func() (string, bool), enabled func() bool, onLink func(string)) *Watcher {
	return &Watcher{read: read, enabled: enabled, onLink: onLink, interval: PollInterval, prompted: map[string]bool{}}
}

func (w *Watcher) Run(ctx context.Context) {
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	w.prime()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.Check()
		}
	}
}

func (w *Watcher) prime() {
	if text, ok := w.read(); ok {
		w.mu.Lock()
		w.last = text
		w.mu.Unlock()
	}
}

func (w *Watcher) Check() {
	text, ok := w.read()
	if !ok {
		return
	}
	w.mu.Lock()
	changed := text != w.last
	w.last = text
	w.mu.Unlock()
	if !changed || !w.enabled() {
		return
	}
	link, ok := NormalizeURL(text)
	if !ok || !IsDownloadLink(link, nil) || !w.markPrompted(link) {
		return
	}
	w.onLink(link)
}

func (w *Watcher) MarkSeen(link string) {
	w.markPrompted(link)
}

func (w *Watcher) markPrompted(link string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.prompted[link] {
		return false
	}
	w.prompted[link] = true
	return true
}
