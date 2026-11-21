package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"time"
)

const SavedDownloadVersion = 1

type SavedDownload struct {
	Version            int            `json:"version"`
	ID                 DownloadID     `json:"id"`
	URL                string         `json:"url"`
	FinalURL           string         `json:"finalUrl"`
	Headers            http.Header    `json:"headers,omitempty"`
	Directory          string         `json:"directory"`
	FileName           string         `json:"fileName"`
	Category           Category       `json:"category"`
	Size               int64          `json:"size"`
	AcceptRanges       bool           `json:"acceptRanges"`
	ETag               string         `json:"etag"`
	LastModified       string         `json:"lastModified"`
	Status             Status         `json:"status"`
	MaxConnections     int            `json:"maxConnections"`
	Segments           []SegmentRange `json:"segments"`
	AddedAt            time.Time      `json:"addedAt"`
	CompletedAt        time.Time      `json:"completedAt,omitzero"`
	ErrorCode          Code           `json:"errorCode"`
	OpenFolderWhenDone bool           `json:"openFolderWhenDone,omitempty"`
	CategoryFolders    bool           `json:"categoryFolders,omitempty"`
	Prepared           bool           `json:"prepared,omitempty"`
	Corrupt            bool           `json:"-"`
}

type StateStore interface {
	Save(SavedDownload) error
	Delete(DownloadID) error
	LoadAll() ([]SavedDownload, error)
}

type HistoryStore interface {
	Append(SavedDownload) error
	Remove(DownloadID) error
	Load() ([]SavedDownload, error)
}

type WriteAtSyncCloser interface {
	WriteAt(p []byte, off int64) (int, error)
	Sync() error
	Close() error
	Truncate(size int64) error
	Stat() (fs.FileInfo, error)
}

type FileOpener interface {
	CreateExclusive(path string) (WriteAtSyncCloser, error)
	OpenExisting(path string) (WriteAtSyncCloser, error)
}

type OSFileOpener struct{}

func (OSFileOpener) CreateExclusive(path string) (WriteAtSyncCloser, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, fmt.Errorf("create part file: %w", err)
	}
	return f, nil
}

func (OSFileOpener) OpenExisting(path string) (WriteAtSyncCloser, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open part file: %w", err)
	}
	return f, nil
}

type memoryStore struct{}

func (memoryStore) Save(SavedDownload) error          { return nil }
func (memoryStore) Delete(DownloadID) error           { return nil }
func (memoryStore) LoadAll() ([]SavedDownload, error) { return nil, nil }
func (memoryStore) Append(SavedDownload) error        { return nil }
func (memoryStore) Remove(DownloadID) error           { return nil }
func (memoryStore) Load() ([]SavedDownload, error)    { return nil, nil }

var ErrStateTooNew = errors.New("state file version is newer than supported")
