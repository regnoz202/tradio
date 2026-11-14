package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"sync"
	"time"
)

type DownloadID string

const PartFileSuffix = ".tradio-part"

type download struct {
	mu                 sync.Mutex
	env                *environment
	id                 DownloadID
	url                string
	finalURL           string
	headers            http.Header
	directory          string
	fileName           string
	category           Category
	categoryFixed      bool
	categoryFolders    bool
	size               int64
	acceptRanges       bool
	etag               string
	lastModified       string
	status             Status
	maxConnections     int
	segments           *SegmentSet
	streamed           int64
	streamDone         bool
	addedAt            time.Time
	completedAt        time.Time
	errorCode          Code
	openFolderWhenDone bool
	prepared           bool
	corrupt            bool

	runID      int
	cancel     context.CancelFunc
	done       chan struct{}
	stopReason Status
	file       WriteAtSyncCloser
	speed      *SpeedMeter
	workers    map[int]*workerInfo
	nextWorker int
	lastErr    error
}

type workerInfo struct {
	segment   *Segment
	speed     *SpeedMeter
	retryAt   time.Time
	connected bool
}

func newDownload(env *environment, id DownloadID, req AddRequest, now time.Time) *download {
	d := &download{
		env:                env,
		id:                 id,
		url:                req.URL,
		headers:            req.Headers.Clone(),
		directory:          req.Directory,
		fileName:           req.FileName,
		categoryFolders:    req.CategoryFolders,
		size:               -1,
		status:             StatusQueued,
		maxConnections:     clampConnections(req.MaxConnections),
		addedAt:            now,
		openFolderWhenDone: req.OpenFolderWhenDone,
	}
	if req.Category != "" {
		d.category, d.categoryFixed = req.Category, true
	}
	return d
}

func clampConnections(n int) int {
	return max(1, min(n, MaxConnectionsPerDownload))
}

func restoreDownload(env *environment, saved SavedDownload) (*download, error) {
	d := &download{
		env: env, id: saved.ID, url: saved.URL, finalURL: saved.FinalURL, headers: saved.Headers,
		directory: saved.Directory, fileName: saved.FileName, category: saved.Category,
		categoryFixed: saved.Category != "", categoryFolders: saved.CategoryFolders,
		size: saved.Size, acceptRanges: saved.AcceptRanges, etag: saved.ETag,
		lastModified: saved.LastModified, status: saved.Status,
		maxConnections: clampConnections(saved.MaxConnections), addedAt: saved.AddedAt,
		completedAt: saved.CompletedAt, errorCode: saved.ErrorCode,
		openFolderWhenDone: saved.OpenFolderWhenDone, prepared: saved.Prepared,
	}
	if saved.Status == StatusCompleted || !d.prepared || !d.acceptRanges || d.size <= 0 {
		return d, nil
	}
	segments, err := RestoreSegmentSet(d.size, saved.Segments)
	if err != nil {
		return nil, fmt.Errorf("restore download %s: %w", saved.ID, err)
	}
	d.segments = segments
	return d, nil
}

func (d *download) partPath() string {
	return filepath.Join(d.directory, d.fileName+PartFileSuffix)
}

func (d *download) savedLocked() SavedDownload {
	saved := SavedDownload{
		Version: SavedDownloadVersion, ID: d.id, URL: d.url, FinalURL: d.finalURL,
		Headers: d.headers, Directory: d.directory, FileName: d.fileName, Category: d.category,
		Size: d.size, AcceptRanges: d.acceptRanges, ETag: d.etag, LastModified: d.lastModified,
		Status: d.status, MaxConnections: d.maxConnections, AddedAt: d.addedAt,
		CompletedAt: d.completedAt, ErrorCode: d.errorCode,
		OpenFolderWhenDone: d.openFolderWhenDone, CategoryFolders: d.categoryFolders, Prepared: d.prepared,
	}
	if d.segments != nil && d.acceptRanges {
		saved.Segments = d.segments.Ranges()
	}
	return saved
}

func (d *download) persist() error {
	d.mu.Lock()
	saved := d.savedLocked()
	file := d.file
	d.mu.Unlock()
	if file != nil {
		if err := file.Sync(); err != nil {
			return fmt.Errorf("sync part file: %w", err)
		}
	}
	if err := d.env.store.Save(saved); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	return nil
}

func (d *download) downloadedLocked() int64 {
	if d.segments != nil {
		return d.segments.Downloaded()
	}
	return d.streamed
}

func (d *download) snapshot(now time.Time) Snapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.snapshotLocked(now)
}

func (d *download) snapshotLocked(now time.Time) Snapshot {
	s := Snapshot{
		ID: d.id, URL: d.url, DisplayURL: displayURL(d.url), FileName: d.fileName,
		Directory: d.directory, Category: d.categoryLocked(), Status: d.status, Size: d.size,
		Downloaded: d.downloadedLocked(), ErrorCode: d.errorCode, AddedAt: d.addedAt,
		CompletedAt: d.completedAt, Resumable: d.acceptRanges, Protocol: protocolOf(d.finalURL, d.url),
		OpenFolderWhenDone: d.openFolderWhenDone, MaxConnections: d.maxConnections,
	}
	if d.status == StatusCompleted && d.size >= 0 {
		s.Downloaded = d.size
	}
	if d.status.Running() && d.speed != nil {
		s.Speed = d.speed.Rate(now)
		s.ETA, s.ETAKnown = EstimateETA(remainingBytes(d.size, s.Downloaded), s.Speed)
	}
	s.Segments, s.ActiveConnections = d.segmentSnapshotsLocked(now)
	return s
}

func remainingBytes(size, downloaded int64) int64 {
	if size < 0 {
		return -1
	}
	return max(0, size-downloaded)
}

func (d *download) categoryLocked() Category {
	if d.category != "" {
		return d.category
	}
	if d.fileName != "" {
		return CategoryFor(d.fileName)
	}
	return CategoryFor(urlFileName(d.url))
}

func (d *download) segmentSnapshotsLocked(now time.Time) ([]SegmentSnapshot, int) {
	owners := make(map[*Segment]*workerInfo, len(d.workers))
	active := 0
	for _, w := range d.workers {
		if w.segment != nil {
			owners[w.segment] = w
		}
		if w.connected {
			active++
		}
	}
	if d.segments == nil {
		return d.streamSegmentLocked(now), active
	}
	out := make([]SegmentSnapshot, 0, len(d.segments.segments))
	for _, seg := range d.segments.segments {
		out = append(out, segmentSnapshot(seg, owners[seg], now))
	}
	return out, active
}

func (d *download) streamSegmentLocked(now time.Time) []SegmentSnapshot {
	if !d.prepared || d.size < 0 {
		return nil
	}
	current := d.streamed
	if d.status == StatusCompleted {
		current = d.size
	}
	snap := SegmentSnapshot{Start: 0, Current: current, End: d.size, State: SegmentWaiting}
	for _, w := range d.workers {
		snap.State, snap.Speed = SegmentActive, w.speed.Rate(now)
	}
	if current >= d.size {
		snap.State = SegmentFinished
	}
	return []SegmentSnapshot{snap}
}

func segmentSnapshot(seg *Segment, w *workerInfo, now time.Time) SegmentSnapshot {
	snap := SegmentSnapshot{Start: seg.Start, Current: seg.Current, End: seg.End, State: SegmentWaiting}
	switch {
	case seg.Done():
		snap.State = SegmentFinished
	case w != nil && w.retryAt.After(now):
		snap.State = SegmentRetrying
		snap.RetryIn = w.retryAt.Sub(now)
	case w != nil:
		snap.State = SegmentActive
		snap.Speed = w.speed.Rate(now)
	}
	return snap
}

func displayURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Host + u.EscapedPath()
}

func urlFileName(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return fileNameFromURL(u)
}

func protocolOf(urls ...string) string {
	for _, raw := range urls {
		if u, err := url.Parse(raw); err == nil && u.Scheme != "" {
			if u.Scheme == "https" {
				return "HTTPS (HTTP/1.1)"
			}
			return "HTTP/1.1"
		}
	}
	return ""
}

var errAllWorkersStopped = errors.New("all connections stopped before the download finished")
