package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/regnoz202/tradio/engine"
	"github.com/regnoz202/tradio/internal/paths"
	"github.com/regnoz202/tradio/internal/settings"
)

const probeTimeout = 20 * time.Second

type DownloadService struct{ core *Core }

func NewDownloadService(core *Core) *DownloadService { return &DownloadService{core: core} }

func serviceError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, engine.ErrNotFound) {
		return errors.New("errors.not_found")
	}
	if errors.Is(err, engine.ErrInvalidTransition) {
		return errors.New("errors.invalid_action")
	}
	return fmt.Errorf("errors.%s", engine.CodeOf(err))
}

func (s *DownloadService) List() []DownloadDTO {
	return toDownloadDTOs(s.core.manager.List())
}

func (s *DownloadService) Get(id string) (DownloadDTO, error) {
	snap, ok := s.core.manager.Get(engine.DownloadID(id))
	if !ok {
		return DownloadDTO{}, serviceError(engine.ErrNotFound)
	}
	return toDownloadDTO(snap), nil
}

func (s *DownloadService) Probe(rawURL string) ProbeDTO {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	result, err := s.core.manager.Probe(ctx, rawURL, nil)
	dto := ProbeDTO{URL: rawURL, Size: -1}
	if err != nil {
		dto.ErrorCode = errorKey(err)
		return dto
	}
	category := engine.CategoryFor(result.FileName)
	root, sorted := s.core.defaultDestination()
	directory := root
	if sorted {
		directory = filepath.Join(root, string(category))
	}
	return ProbeDTO{
		URL: rawURL, FinalURL: result.FinalURL, FileName: result.FileName, ContentType: result.ContentType,
		Category: string(category), Size: result.Size, Resumable: result.AcceptRanges, Directory: directory,
	}
}

func (s *DownloadService) Add(dto AddDTO) (string, error) {
	id, err := s.core.manager.Add(context.Background(), s.core.buildRequest(dto, nil))
	return string(id), serviceError(err)
}

func (s *DownloadService) AddMany(urls []string) []AddResultDTO {
	return s.core.AddURLs(urls, nil)
}

func (s *DownloadService) Start(id string) error {
	return serviceError(s.core.manager.Start(engine.DownloadID(id)))
}

func (s *DownloadService) Pause(id string) error {
	return serviceError(s.core.manager.Pause(engine.DownloadID(id)))
}

func (s *DownloadService) Resume(id string) error {
	return serviceError(s.core.manager.Resume(engine.DownloadID(id)))
}

func (s *DownloadService) Cancel(id string, deleteFile bool) error {
	return serviceError(s.core.manager.Cancel(engine.DownloadID(id), deleteFile))
}

func (s *DownloadService) Retry(id string) error {
	return serviceError(s.core.manager.Retry(engine.DownloadID(id)))
}

func (s *DownloadService) RestartFromZero(id string) error {
	return serviceError(s.core.manager.RestartFromZero(engine.DownloadID(id)))
}

func (s *DownloadService) PauseAll() error { return serviceError(s.core.manager.PauseAll()) }

func (s *DownloadService) ResumeAll() error { return serviceError(s.core.manager.ResumeAll()) }

func (s *DownloadService) OpenFile(id string) error {
	path, err := s.completedPath(id)
	if err != nil {
		return err
	}
	return s.core.platform.OpenPath(path)
}

func (s *DownloadService) RevealInFolder(id string) error {
	snap, ok := s.core.manager.Get(engine.DownloadID(id))
	if !ok {
		return serviceError(engine.ErrNotFound)
	}
	if snap.Status != engine.StatusCompleted {
		return s.core.platform.OpenPath(snap.Directory)
	}
	return s.core.platform.RevealPath(filepath.Join(snap.Directory, snap.FileName))
}

func (s *DownloadService) completedPath(id string) (string, error) {
	snap, ok := s.core.manager.Get(engine.DownloadID(id))
	if !ok {
		return "", serviceError(engine.ErrNotFound)
	}
	if snap.Status != engine.StatusCompleted {
		return "", serviceError(engine.ErrInvalidTransition)
	}
	return filepath.Join(snap.Directory, snap.FileName), nil
}

type SettingsService struct {
	core    *Core
	pairing PairingProvider
}

type PairingProvider interface {
	Token() string
	Reset() (string, error)
	Connected() bool
}

type noPairing struct{}

func (noPairing) Token() string          { return "" }
func (noPairing) Reset() (string, error) { return "", nil }
func (noPairing) Connected() bool        { return false }

func NewSettingsService(core *Core, pairing PairingProvider) *SettingsService {
	if pairing == nil {
		pairing = noPairing{}
	}
	return &SettingsService{core: core, pairing: pairing}
}

func (s *SettingsService) Get() settings.Settings { return s.core.settings.Get() }

func (s *SettingsService) Save(next settings.Settings) (settings.Settings, error) {
	saved, err := s.core.applySettings(next)
	if err != nil {
		return saved, errors.New("errors.settings_not_saved")
	}
	return saved, nil
}

func (s *SettingsService) ChooseFolder() (string, error) {
	current := s.core.settings.Get()
	folder, err := s.core.platform.ChooseFolder(TextFor(current.Language).ChooseFolder, paths.ExistingAncestor(current.DownloadRoot))
	if err != nil {
		s.core.logger.Warn("open folder picker", "error", err)
		return "", errors.New("errors.folder_picker")
	}
	return folder, nil
}

type MoveResultDTO struct {
	Moved  int `json:"moved"`
	Failed int `json:"failed"`
}

func (s *SettingsService) MoveDownloads(oldRoot, newRoot string) (MoveResultDTO, error) {
	if oldRoot == "" || newRoot == "" {
		return MoveResultDTO{}, errors.New("errors.invalid_action")
	}
	result, err := s.core.manager.Relocate(context.Background(), oldRoot, newRoot)
	if errors.Is(err, engine.ErrRelocating) {
		return MoveResultDTO{}, errors.New("errors.move_in_progress")
	}
	if err != nil {
		return MoveResultDTO{}, serviceError(err)
	}
	return MoveResultDTO{Moved: result.Moved, Failed: len(result.Failed)}, nil
}

func (s *SettingsService) DefaultDownloadRoot() string { return s.core.settings.DefaultRoot() }

func (s *SettingsService) PairingToken() string { return s.pairing.Token() }

func (s *SettingsService) ResetPairing() (string, error) {
	token, err := s.pairing.Reset()
	if err != nil {
		return "", errors.New("errors.pairing_reset")
	}
	return token, nil
}

func (s *SettingsService) ExtensionConnected() bool { return s.pairing.Connected() }

type SystemService struct{ core *Core }

func NewSystemService(core *Core) *SystemService { return &SystemService{core: core} }

func (s *SystemService) ClipboardText() string {
	text, _ := s.core.platform.ClipboardText()
	return text
}

func (s *SystemService) AppVersion() string { return s.core.version }

func (s *SystemService) PendingClipboardPrompt() *ClipboardPromptDTO {
	return s.core.takePendingPrompt()
}

func (s *SystemService) TakeOpenAddURL() bool { return s.core.platform.TakeOpenAddURL() }

func (s *SystemService) DismissClipboardURL(rawURL string) { s.core.watcher.MarkSeen(rawURL) }

func (s *SystemService) Quit() { s.core.platform.Quit() }
