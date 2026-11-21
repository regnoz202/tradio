package paths

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/regnoz202/tradio/engine"
)

const (
	AppDirName       = "Tradio"
	DownloadsSubdir  = "Tradio Downloads"
	settingsFileName = "settings.json"
)

type Layout struct {
	ConfigDir string
}

func DefaultLayout() (Layout, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return Layout{}, fmt.Errorf("find user config dir: %w", err)
	}
	return Layout{ConfigDir: filepath.Join(base, AppDirName)}, nil
}

func (l Layout) SettingsFile() string { return filepath.Join(l.ConfigDir, settingsFileName) }
func (l Layout) DownloadsDir() string { return filepath.Join(l.ConfigDir, "downloads") }
func (l Layout) HistoryFile() string  { return filepath.Join(l.ConfigDir, "history.json") }
func (l Layout) PairingFile() string  { return filepath.Join(l.ConfigDir, "pairing.json") }
func (l Layout) LogsDir() string      { return filepath.Join(l.ConfigDir, "logs") }

func DefaultDownloadRoot() string {
	return filepath.Join(downloadsDir(), DownloadsSubdir)
}

func CategoryDir(root string, category engine.Category) string {
	return filepath.Join(root, string(category))
}

func homeDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return home
}

func xdgDownloadDir(home string) string {
	configHome := os.Getenv("XDG_CONFIG_HOME")
	if configHome == "" {
		configHome = filepath.Join(home, ".config")
	}
	data, err := os.ReadFile(filepath.Join(configHome, "user-dirs.dirs"))
	if err == nil {
		if dir, ok := ParseUserDirs(string(data), home); ok {
			return dir
		}
	}
	return filepath.Join(home, "Downloads")
}

func ParseUserDirs(content, home string) (string, bool) {
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "#") {
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found || strings.TrimSpace(key) != "XDG_DOWNLOAD_DIR" {
			continue
		}
		value = strings.Trim(strings.TrimSpace(value), `"`)
		value = strings.ReplaceAll(value, "${HOME}", home)
		value = strings.ReplaceAll(value, "$HOME", home)
		if value == "" || !filepath.IsAbs(filepath.FromSlash(value)) && !strings.HasPrefix(value, "/") {
			return "", false
		}
		return filepath.Clean(filepath.FromSlash(value)), true
	}
	return "", false
}

func EnsureWritableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	probe, err := os.CreateTemp(dir, ".tradio-write-check-*")
	if err != nil {
		return fmt.Errorf("folder is not writable: %w", err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

func ExistingAncestor(path string) string {
	if path == "" {
		return ""
	}
	current := filepath.Clean(path)
	for {
		if info, err := os.Stat(current); err == nil && info.IsDir() {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			return ""
		}
		current = parent
	}
}
