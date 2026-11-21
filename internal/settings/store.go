package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"

	"github.com/regnoz202/tradio/internal/store"
)

type Store struct {
	path        string
	defaultRoot string
	logger      *slog.Logger
	mu          sync.Mutex
	current     Settings
	extra       map[string]json.RawMessage
}

func NewStore(path, defaultRoot string, logger *slog.Logger) *Store {
	return &Store{path: path, defaultRoot: defaultRoot, logger: logger, current: Defaults(defaultRoot)}
}

func (s *Store) DefaultRoot() string { return s.defaultRoot }

func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		s.current = Defaults(s.defaultRoot)
		return s.current, s.writeLocked()
	}
	if err != nil {
		return s.current, fmt.Errorf("read settings: %w", err)
	}
	loaded, changed := s.decode(data)
	s.current = loaded
	if changed {
		return s.current, s.writeLocked()
	}
	return s.current, nil
}

func (s *Store) decode(data []byte) (Settings, bool) {
	raw := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &raw); err != nil {
		s.logger.Warn("settings file is not valid JSON; using defaults")
		s.extra = nil
		return Defaults(s.defaultRoot), true
	}
	s.extra = raw
	version := 0
	if v, ok := raw["version"]; ok {
		_ = json.Unmarshal(v, &version)
	}
	if version > CurrentVersion {
		s.logger.Warn("settings file is from a newer version; using defaults", "version", version)
		return Defaults(s.defaultRoot), false
	}
	parsed := Defaults(s.defaultRoot)
	for key, value := range raw {
		if err := decodeField(&parsed, key, value); err != nil {
			s.logger.Warn("invalid settings value; using default", "key", key)
		}
	}
	normalized := parsed.Normalize(s.defaultRoot)
	return normalized, normalized != parsed || version != CurrentVersion
}

func decodeField(target *Settings, key string, value json.RawMessage) error {
	fragment, err := json.Marshal(map[string]json.RawMessage{key: value})
	if err != nil {
		return fmt.Errorf("encode field: %w", err)
	}
	backup := *target
	if err := json.Unmarshal(fragment, target); err != nil {
		*target = backup
		return fmt.Errorf("decode field %s: %w", key, err)
	}
	return nil
}

func (s *Store) Get() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

func (s *Store) Save(next Settings) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = next.Normalize(s.defaultRoot)
	return s.current, s.writeLocked()
}

func (s *Store) writeLocked() error {
	merged := make(map[string]json.RawMessage, len(s.extra)+24)
	for k, v := range s.extra {
		merged[k] = v
	}
	known, err := json.Marshal(s.current)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	fields := map[string]json.RawMessage{}
	if err := json.Unmarshal(known, &fields); err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	for k, v := range fields {
		merged[k] = v
	}
	merged["version"] = json.RawMessage(fmt.Sprint(CurrentVersion))
	data, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	if err := store.WriteFileAtomic(s.path, data, 0o600); err != nil {
		return fmt.Errorf("write settings: %w", err)
	}
	return nil
}
