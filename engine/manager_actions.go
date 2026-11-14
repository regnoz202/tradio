package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (m *Manager) Add(_ context.Context, req AddRequest) (DownloadID, error) {
	if err := ValidateURL(req.URL); err != nil {
		return "", err
	}
	req.URL = strings.TrimSpace(req.URL)
	if req.MaxConnections <= 0 {
		req.MaxConnections = m.env.currentLimits().MaxConnections
	}
	d := newDownload(m.env, newDownloadID(), req, m.env.clock.Now())
	if err := d.persist(); err != nil {
		return "", err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return "", ErrShutdown
	}
	m.downloads[d.id] = d
	m.bus.publish(Event{Kind: EventAdded, ID: d.id, Download: d.snapshot(m.env.clock.Now())})
	if req.StartImmediately && !m.relocating {
		return d.id, m.startLocked(d)
	}
	m.scheduleLocked()
	return d.id, nil
}

func (m *Manager) lookupLocked(id DownloadID) (*download, error) {
	d, ok := m.downloads[id]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return d, nil
}

func (m *Manager) runningCountLocked() int {
	count := 0
	for _, d := range m.downloads {
		if d.statusValue().Running() {
			count++
		}
	}
	return count
}

func (m *Manager) scheduleLocked() {
	if m.closed || m.relocating {
		return
	}
	free := m.env.currentLimits().MaxConcurrentDownloads - m.runningCountLocked()
	if free <= 0 {
		return
	}
	for _, d := range m.sortedLocked(StatusQueued) {
		if free == 0 {
			return
		}
		if err := m.startLocked(d); err == nil {
			free--
		}
	}
}

func (m *Manager) sortedLocked(status Status) []*download {
	var out []*download
	for _, d := range m.downloads {
		if d.statusValue() == status {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].addedAt.Before(out[j].addedAt) })
	return out
}

func (m *Manager) startLocked(d *download) error {
	if m.closed {
		return ErrShutdown
	}
	if m.relocating {
		return ErrRelocating
	}
	d.mu.Lock()
	to := StatusProbing
	if d.status == StatusPaused {
		to = StatusDownloading
	}
	if d.corrupt {
		d.mu.Unlock()
		return newError(CodeStateCorrupt, errors.New("saved state is corrupt"))
	}
	if err := checkTransition(d.status, to); err != nil {
		d.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithCancel(m.ctx)
	prev, done := d.done, make(chan struct{})
	d.status, d.done, d.cancel, d.stopReason = to, done, cancel, ""
	d.runID++
	runID := d.runID
	d.lastErr, d.errorCode = nil, CodeNone
	d.mu.Unlock()
	m.publishStatus(d)
	m.wg.Add(1)
	go m.execute(d, ctx, runID, prev, done)
	return nil
}

func (m *Manager) execute(d *download, ctx context.Context, runID int, prev, done chan struct{}) {
	defer m.wg.Done()
	defer close(done)
	if prev != nil {
		<-prev
	}
	if d.statusValue() == StatusCompleted {
		return
	}
	err := d.run(ctx)
	m.finish(d, runID, err)
}

func (m *Manager) finish(d *download, runID int, err error) {
	d.mu.Lock()
	current, reason := d.runID == runID, d.stopReason
	d.mu.Unlock()
	switch {
	case err == nil && reason != StatusCanceled:
		m.completeDownload(d)
	case reason == StatusCanceled:
	case !current:
		m.persistLogged(d)
	case reason != "" || m.ctx.Err() != nil && errors.Is(err, context.Canceled):
		m.persistLogged(d)
	default:
		m.failDownload(d, err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.scheduleLocked()
}

func (m *Manager) persistLogged(d *download) {
	if err := d.persist(); err != nil {
		m.env.logger.Warn("persist download", "id", d.id, "error", err)
	}
}

func (m *Manager) completeDownload(d *download) {
	d.mu.Lock()
	d.status, d.errorCode = StatusCompleted, CodeNone
	saved := d.savedLocked()
	d.mu.Unlock()
	if err := m.env.store.Delete(d.id); err != nil {
		m.env.logger.Warn("delete state", "id", d.id, "error", err)
	}
	if err := m.env.history.Append(saved); err != nil {
		m.env.logger.Warn("append history", "id", d.id, "error", err)
	}
	m.env.logger.Info("download completed", "id", d.id)
	m.bus.publish(Event{Kind: EventCompleted, ID: d.id, Download: d.snapshot(m.env.clock.Now())})
}

func (m *Manager) failDownload(d *download, err error) {
	d.mu.Lock()
	if CanTransition(d.status, StatusFailed) {
		d.status = StatusFailed
	}
	d.errorCode = CodeOf(err)
	d.mu.Unlock()
	m.env.logger.Warn("download failed", "id", d.id, "code", CodeOf(err), "error", err)
	m.persistLogged(d)
	m.bus.publish(Event{Kind: EventFailed, ID: d.id, Download: d.snapshot(m.env.clock.Now())})
}

func (m *Manager) Start(id DownloadID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, err := m.lookupLocked(id)
	if err != nil {
		return err
	}
	return m.startLocked(d)
}

func (m *Manager) Pause(id DownloadID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, err := m.lookupLocked(id)
	if err != nil {
		return err
	}
	if err := m.pauseLocked(d); err != nil {
		return err
	}
	m.scheduleLocked()
	return nil
}

func (m *Manager) pauseLocked(d *download) error {
	d.mu.Lock()
	if err := checkTransition(d.status, StatusPaused); err != nil {
		d.mu.Unlock()
		return err
	}
	running := d.status.Running()
	d.status, d.stopReason = StatusPaused, StatusPaused
	cancel := d.cancel
	d.mu.Unlock()
	if running && cancel != nil {
		cancel()
	} else {
		m.persistLogged(d)
	}
	m.publishStatus(d)
	return nil
}

func (m *Manager) Resume(id DownloadID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, err := m.lookupLocked(id)
	if err != nil {
		return err
	}
	return m.resumeLocked(d)
}

func (m *Manager) resumeLocked(d *download) error {
	if d.statusValue() != StatusPaused {
		return fmt.Errorf("%w: resume requires paused", ErrInvalidTransition)
	}
	if m.runningCountLocked() < m.env.currentLimits().MaxConcurrentDownloads {
		return m.startLocked(d)
	}
	return m.requeueLocked(d)
}

func (m *Manager) requeueLocked(d *download) error {
	d.mu.Lock()
	if err := checkTransition(d.status, StatusQueued); err != nil {
		d.mu.Unlock()
		return err
	}
	d.status, d.errorCode = StatusQueued, CodeNone
	d.mu.Unlock()
	m.persistLogged(d)
	m.publishStatus(d)
	return nil
}

func (m *Manager) PauseAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.downloads {
		status := d.statusValue()
		if status.Running() || status == StatusQueued {
			_ = m.pauseLocked(d)
		}
	}
	return nil
}

func (m *Manager) ResumeAll() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.sortedLocked(StatusPaused) {
		_ = m.resumeLocked(d)
	}
	return nil
}

func (m *Manager) Retry(id DownloadID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, err := m.lookupLocked(id)
	if err != nil {
		return err
	}
	if d.corrupt || d.statusValue() != StatusFailed {
		return fmt.Errorf("%w: retry requires a failed download", ErrInvalidTransition)
	}
	if err := m.requeueLocked(d); err != nil {
		return err
	}
	m.scheduleLocked()
	return nil
}

func (m *Manager) RestartFromZero(id DownloadID) error {
	m.mu.Lock()
	d, err := m.lookupLocked(id)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	status := d.statusValue()
	if d.corrupt || (status != StatusFailed && status != StatusPaused) {
		m.mu.Unlock()
		return fmt.Errorf("%w: restart requires a failed or paused download", ErrInvalidTransition)
	}
	done := d.doneChannel()
	m.mu.Unlock()
	m.waitDone(done)
	d.resetForRestart()
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.requeueLocked(d); err != nil {
		return err
	}
	m.scheduleLocked()
	return nil
}

func (d *download) doneChannel() chan struct{} {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.done
}

func (d *download) resetForRestart() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.prepared {
		if err := os.Remove(d.partPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			d.env.logger.Warn("remove part file", "id", d.id, "error", err)
		}
	}
	d.prepared, d.segments, d.streamed, d.streamDone = false, nil, 0, false
	d.etag, d.lastModified, d.size, d.finalURL = "", "", -1, ""
}

func (m *Manager) waitDone(done chan struct{}) {
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(m.cancelTimeout):
		m.env.logger.Warn("download did not stop in time")
	}
}

func (m *Manager) Cancel(id DownloadID, deleteFile bool) error {
	m.mu.Lock()
	d, err := m.lookupLocked(id)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	if d.statusValue() == StatusCompleted {
		defer m.mu.Unlock()
		return m.removeCompletedLocked(d, deleteFile)
	}
	d.mu.Lock()
	if err := checkTransition(d.status, StatusCanceled); err != nil {
		d.mu.Unlock()
		m.mu.Unlock()
		return err
	}
	d.status, d.stopReason = StatusCanceled, StatusCanceled
	cancel, done := d.cancel, d.done
	d.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	delete(m.downloads, id)
	m.bus.publish(Event{Kind: EventRemoved, ID: id})
	m.scheduleLocked()
	m.mu.Unlock()
	m.waitDone(done)
	return m.cleanupCanceled(d, deleteFile)
}

func (m *Manager) cleanupCanceled(d *download, deleteFile bool) error {
	if err := m.env.store.Delete(d.id); err != nil {
		return fmt.Errorf("delete state: %w", err)
	}
	d.mu.Lock()
	prepared, path := d.prepared, d.partPath()
	d.mu.Unlock()
	if deleteFile && prepared {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove part file: %w", err)
		}
	}
	return nil
}

func (m *Manager) removeCompletedLocked(d *download, deleteFile bool) error {
	delete(m.downloads, d.id)
	if err := m.env.history.Remove(d.id); err != nil {
		m.env.logger.Warn("remove history", "id", d.id, "error", err)
	}
	m.bus.publish(Event{Kind: EventRemoved, ID: d.id})
	if !deleteFile {
		return nil
	}
	d.mu.Lock()
	path := filepath.Join(d.directory, d.fileName)
	d.mu.Unlock()
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove file: %w", err)
	}
	return nil
}
