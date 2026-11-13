package engine

import (
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/regnoz202/tradio/engine/clock"
)

type SegmentState string

const (
	SegmentActive   SegmentState = "active"
	SegmentFinished SegmentState = "finished"
	SegmentRetrying SegmentState = "retrying"
	SegmentWaiting  SegmentState = "waiting"
)

type SegmentSnapshot struct {
	Start   int64
	Current int64
	End     int64
	State   SegmentState
	Speed   float64
	RetryIn time.Duration
}

type Snapshot struct {
	ID                 DownloadID
	URL                string
	DisplayURL         string
	FileName           string
	Directory          string
	Category           Category
	Status             Status
	Size               int64
	Downloaded         int64
	Speed              float64
	ETA                time.Duration
	ETAKnown           bool
	Segments           []SegmentSnapshot
	ActiveConnections  int
	MaxConnections     int
	ErrorCode          Code
	AddedAt            time.Time
	CompletedAt        time.Time
	Resumable          bool
	Protocol           string
	OpenFolderWhenDone bool
}

type Limits struct {
	MaxConnections         int
	MaxConcurrentDownloads int
	SpeedLimitBytesPerSec  int64
	RetryCount             int
	ReadTimeout            time.Duration
}

func DefaultLimits() Limits {
	return Limits{MaxConnections: 8, MaxConcurrentDownloads: 3, RetryCount: 5, ReadTimeout: 30 * time.Second}
}

func (l Limits) normalized() Limits {
	defaults := DefaultLimits()
	l.MaxConnections = clampConnections(l.MaxConnections)
	l.MaxConcurrentDownloads = max(1, min(l.MaxConcurrentDownloads, MaxConcurrentDownloads))
	l.RetryCount = max(0, min(l.RetryCount, 20))
	if l.ReadTimeout <= 0 {
		l.ReadTimeout = defaults.ReadTimeout
	}
	l.SpeedLimitBytesPerSec = max(0, l.SpeedLimitBytesPerSec)
	return l
}

type AddRequest struct {
	URL                string
	Headers            http.Header
	Directory          string
	FileName           string
	Category           Category
	CategoryFolders    bool
	MaxConnections     int
	StartImmediately   bool
	OpenFolderWhenDone bool
}

type environment struct {
	req             requester
	clock           clock.Clock
	store           StateStore
	history         HistoryStore
	files           FileOpener
	limiter         *Limiter
	logger          *slog.Logger
	freeSpace       func(dir string) (int64, error)
	random          func() float64
	limits          atomic.Pointer[Limits]
	persistInterval time.Duration
	statusChanged   func(*download)
}

func (e *environment) currentLimits() Limits {
	return *e.limits.Load()
}

func defaultRandom() float64 { return rand.Float64() }
