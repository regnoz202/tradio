package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/regnoz202/tradio/engine"
)

const (
	privateFileMode = 0o600
	historyLimit    = 500
	historyVersion  = 1
)

var validID = regexp.MustCompile(`^[0-9a-zA-Z_-]{1,64}$`)

type DownloadStore struct {
	dir    string
	logger *slog.Logger
	mu     sync.Mutex
}

func NewDownloadStore(dir string, logger *slog.Logger) *DownloadStore {
	return &DownloadStore{dir: dir, logger: logger}
}

func (s *DownloadStore) path(id engine.DownloadID) (string, error) {
	if !validID.MatchString(string(id)) {
		return "", fmt.Errorf("invalid download id %q", id)
	}
	return filepath.Join(s.dir, string(id)+".json"), nil
}

func (s *DownloadStore) Save(d engine.SavedDownload) error {
	path, err := s.path(d.ID)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return fmt.Errorf("encode download state: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return WriteFileAtomic(path, data, privateFileMode)
}

func (s *DownloadStore) Delete(id engine.DownloadID) error {
	path, err := s.path(id)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete download state: %w", err)
	}
	return nil
}

func (s *DownloadStore) LoadAll() ([]engine.SavedDownload, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read state directory: %w", err)
	}
	var out []engine.SavedDownload
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".tmp") {
			_ = os.Remove(filepath.Join(s.dir, name))
			continue
		}
		if e.IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		if d, ok := s.loadOne(name); ok {
			out = append(out, d)
		}
	}
	return out, nil
}

func (s *DownloadStore) loadOne(name string) (engine.SavedDownload, bool) {
	id := engine.DownloadID(strings.TrimSuffix(name, ".json"))
	corrupt := engine.SavedDownload{ID: id, FileName: name, Corrupt: true}
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		s.logger.Warn("read download state", "file", name, "error", err)
		return corrupt, true
	}
	var d engine.SavedDownload
	if err := json.Unmarshal(data, &d); err != nil || d.ID != id {
		s.logger.Warn("corrupt download state", "file", name)
		return corrupt, true
	}
	if d.Version > engine.SavedDownloadVersion {
		s.logger.Warn("download state is from a newer version; skipped", "file", name, "version", d.Version)
		return engine.SavedDownload{}, false
	}
	d.Version = engine.SavedDownloadVersion
	return d, true
}

type HistoryStore struct {
	path   string
	logger *slog.Logger
	mu     sync.Mutex
}

type historyFile struct {
	Version   int                    `json:"version"`
	Downloads []engine.SavedDownload `json:"downloads"`
}

func NewHistoryStore(path string, logger *slog.Logger) *HistoryStore {
	return &HistoryStore{path: path, logger: logger}
}

func (h *HistoryStore) Load() ([]engine.SavedDownload, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.readLocked()
}

func (h *HistoryStore) readLocked() ([]engine.SavedDownload, error) {
	data, err := os.ReadFile(h.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read history: %w", err)
	}
	var file historyFile
	if err := json.Unmarshal(data, &file); err != nil {
		h.logger.Warn("corrupt history file; starting empty")
		return nil, nil
	}
	if file.Version > historyVersion {
		h.logger.Warn("history is from a newer version; ignored", "version", file.Version)
		return nil, nil
	}
	return file.Downloads, nil
}

func (h *HistoryStore) Append(d engine.SavedDownload) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	items, err := h.readLocked()
	if err != nil {
		return err
	}
	d.Headers, d.Segments = nil, nil
	items = append(items, d)
	if len(items) > historyLimit {
		items = items[len(items)-historyLimit:]
	}
	return h.writeLocked(items)
}

func (h *HistoryStore) Remove(id engine.DownloadID) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	items, err := h.readLocked()
	if err != nil {
		return err
	}
	kept := items[:0]
	for _, item := range items {
		if item.ID != id {
			kept = append(kept, item)
		}
	}
	return h.writeLocked(kept)
}

func (h *HistoryStore) writeLocked(items []engine.SavedDownload) error {
	data, err := json.MarshalIndent(historyFile{Version: historyVersion, Downloads: items}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode history: %w", err)
	}
	return WriteFileAtomic(h.path, data, privateFileMode)
}
