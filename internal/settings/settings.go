package settings

import (
	"math"
	"path/filepath"
	"time"

	"github.com/regnoz202/tradio/engine"
)

const CurrentVersion = 1

type Settings struct {
	Language                string  `json:"language"`
	DownloadRoot            string  `json:"downloadRoot"`
	SortIntoCategoryFolders bool    `json:"sortIntoCategoryFolders"`
	CloseToTray             bool    `json:"closeToTray"`
	LaunchAtLogin           bool    `json:"launchAtLogin"`
	NotifyOnComplete        bool    `json:"notifyOnComplete"`
	ResumeOnStart           bool    `json:"resumeOnStart"`
	MaxConnections          int     `json:"maxConnections"`
	MaxConcurrentDownloads  int     `json:"maxConcurrentDownloads"`
	SpeedLimitEnabled       bool    `json:"speedLimitEnabled"`
	SpeedLimitMBps          float64 `json:"speedLimitMBps"`
	RetryCount              int     `json:"retryCount"`
	ReadTimeoutSeconds      int     `json:"readTimeoutSeconds"`
	PasteStartsDownload     bool    `json:"pasteStartsDownload"`
	ClipboardDetection      bool    `json:"clipboardDetection"`
	ExtensionEnabled        bool    `json:"extensionEnabled"`
	ExtensionPort           int     `json:"extensionPort"`
	FocusOnCapture          bool    `json:"focusOnCapture"`
	RowDensity              string  `json:"rowDensity"`
	Theme                   string  `json:"theme"`
}

func Defaults(downloadRoot string) Settings {
	return Settings{
		Language:                "en",
		DownloadRoot:            downloadRoot,
		SortIntoCategoryFolders: true,
		CloseToTray:             true,
		NotifyOnComplete:        true,
		ResumeOnStart:           true,
		MaxConnections:          8,
		MaxConcurrentDownloads:  3,
		SpeedLimitMBps:          10,
		RetryCount:              5,
		ReadTimeoutSeconds:      30,
		PasteStartsDownload:     true,
		ClipboardDetection:      true,
		ExtensionEnabled:        true,
		RowDensity:              "comfortable",
		Theme:                   "dark",
	}
}

func (s Settings) Normalize(defaultRoot string) Settings {
	s.Language = oneOf(s.Language, "en", "en", "id")
	s.RowDensity = oneOf(s.RowDensity, "comfortable", "comfortable", "compact")
	s.Theme = "dark"
	if s.DownloadRoot == "" || !filepath.IsAbs(s.DownloadRoot) {
		s.DownloadRoot = defaultRoot
	}
	s.DownloadRoot = filepath.Clean(s.DownloadRoot)
	s.MaxConnections = clampInt(s.MaxConnections, 1, engine.MaxConnectionsPerDownload)
	s.MaxConcurrentDownloads = clampInt(s.MaxConcurrentDownloads, 1, engine.MaxConcurrentDownloads)
	s.SpeedLimitMBps = clampFloat(s.SpeedLimitMBps, 0.1, 1000)
	s.RetryCount = clampInt(s.RetryCount, 0, 20)
	s.ReadTimeoutSeconds = clampInt(s.ReadTimeoutSeconds, 5, 300)
	s.ExtensionPort = clampInt(s.ExtensionPort, 0, 65535)
	return s
}

func oneOf(value, fallback string, allowed ...string) string {
	for _, a := range allowed {
		if value == a {
			return value
		}
	}
	return fallback
}

func clampInt(v, lo, hi int) int { return max(lo, min(v, hi)) }

func clampFloat(v, lo, hi float64) float64 {
	if math.IsNaN(v) {
		return lo
	}
	return max(lo, min(v, hi))
}

func (s Settings) Limits() engine.Limits {
	limits := engine.Limits{
		MaxConnections:         s.MaxConnections,
		MaxConcurrentDownloads: s.MaxConcurrentDownloads,
		RetryCount:             s.RetryCount,
		ReadTimeout:            time.Duration(s.ReadTimeoutSeconds) * time.Second,
	}
	if s.SpeedLimitEnabled {
		limits.SpeedLimitBytesPerSec = int64(s.SpeedLimitMBps * 1_000_000)
	}
	return limits
}
