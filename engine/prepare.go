package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	freeSpaceMargin   = 16 << 20
	maxNameCandidates = 10000
)

func (e *environment) waitRetry(ctx context.Context, attempt int, err error, onWait func(time.Time)) error {
	delay, ok := retryDelay(err)
	if !ok {
		delay = BackoffDuration(attempt, e.random)
	}
	if onWait != nil {
		onWait(e.clock.Now().Add(delay))
	}
	timer := e.clock.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (e *environment) probeWithRetry(ctx context.Context, rawURL string, headers http.Header, attempts int) (ProbeResult, error) {
	for attempt := 0; ; attempt++ {
		result, err := e.req.probeOnce(ctx, rawURL, headers, true)
		if err == nil || !IsRetryable(err) || attempt >= attempts {
			return result, err
		}
		if waitErr := e.waitRetry(ctx, attempt, err, nil); waitErr != nil {
			return ProbeResult{}, waitErr
		}
	}
}

func (d *download) prepare(ctx context.Context) error {
	d.mu.Lock()
	prepared, rawURL, headers := d.prepared, d.url, d.headers
	d.mu.Unlock()
	probe, err := d.env.probeWithRetry(ctx, rawURL, headers, d.env.currentLimits().RetryCount)
	if err != nil {
		return err
	}
	if !prepared {
		return d.prepareFresh(probe)
	}
	return d.prepareResume(probe)
}

func (d *download) applyProbeLocked(probe ProbeResult) {
	d.finalURL = probe.FinalURL
	d.size = probe.Size
	d.acceptRanges = probe.AcceptRanges
	d.etag = probe.ETag
	d.lastModified = probe.LastModified
	if d.fileName == "" {
		d.fileName = probe.FileName
	}
	d.fileName = SanitizeFileName(d.fileName)
	if !d.categoryFixed {
		d.category = CategoryFor(d.fileName)
	}
}

func (d *download) prepareFresh(probe ProbeResult) error {
	d.mu.Lock()
	d.applyProbeLocked(probe)
	dir, name, size := d.directory, d.fileName, d.size
	if d.categoryFolders {
		dir = filepath.Join(dir, string(d.category))
	}
	d.mu.Unlock()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return newError(CodeDestinationNotWritable, fmt.Errorf("create folder: %w", err))
	}
	if err := d.env.checkFreeSpace(dir, size); err != nil {
		return err
	}
	file, finalName, err := createPartFile(d.env.files, dir, name)
	if err != nil {
		return err
	}
	if err := preallocate(file, size); err != nil {
		_ = file.Close()
		_ = os.Remove(filepath.Join(dir, finalName+PartFileSuffix))
		return err
	}
	d.mu.Lock()
	d.directory, d.fileName, d.categoryFolders = dir, finalName, false
	d.file, d.prepared, d.streamed = file, true, 0
	d.segments = nil
	if d.acceptRanges && d.size > 0 {
		d.segments = NewSegmentSet(d.size)
	}
	d.mu.Unlock()
	return d.persist()
}

func preallocate(file WriteAtSyncCloser, size int64) error {
	if size <= 0 {
		return nil
	}
	if err := file.Truncate(size); err != nil {
		return classifyDiskError(fmt.Errorf("preallocate part file: %w", err))
	}
	return nil
}

func (e *environment) checkFreeSpace(dir string, size int64) error {
	if size < 0 || e.freeSpace == nil {
		return nil
	}
	available, err := e.freeSpace(dir)
	if err != nil {
		e.logger.Warn("free space check failed", "error", err)
		return nil
	}
	if available < size+freeSpaceMargin {
		return &Error{Code: CodeDiskFull, Err: fmt.Errorf("need %d bytes in %s, %d available", size+freeSpaceMargin, dir, available)}
	}
	return nil
}

func createPartFile(files FileOpener, dir, name string) (WriteAtSyncCloser, string, error) {
	taken := map[string]bool{}
	for i := 0; i < maxNameCandidates; i++ {
		candidate := UniqueFileName(name, func(n string) bool {
			return taken[n] || pathExists(filepath.Join(dir, n)) || pathExists(filepath.Join(dir, n+PartFileSuffix))
		})
		file, err := files.CreateExclusive(filepath.Join(dir, candidate+PartFileSuffix))
		if err == nil {
			return file, candidate, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, "", classifyCreateError(err)
		}
		taken[candidate] = true
	}
	return nil, "", newError(CodeDestinationNotWritable, errors.New("no free file name"))
}

func classifyCreateError(err error) error {
	if isDiskFull(err) {
		return newError(CodeDiskFull, err)
	}
	return newError(CodeDestinationNotWritable, err)
}

func classifyDiskError(err error) error {
	if isDiskFull(err) {
		return newError(CodeDiskFull, err)
	}
	return newError(CodeFileSystem, err)
}

func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}

func (d *download) sourceChangedLocked(probe ProbeResult) bool {
	return !probe.AcceptRanges || probe.Size != d.size ||
		(d.etag != "" && probe.ETag != d.etag) ||
		(d.lastModified != "" && probe.LastModified != d.lastModified)
}

func (d *download) prepareResume(probe ProbeResult) error {
	d.mu.Lock()
	resumable := d.acceptRanges && d.size > 0
	if resumable && d.sourceChangedLocked(probe) {
		d.mu.Unlock()
		return newError(CodeSourceChanged, errors.New("size or validators differ from the stored values"))
	}
	if !resumable {
		d.applyProbeLocked(probe)
	}
	d.finalURL = probe.FinalURL
	path, size := d.partPath(), d.size
	d.mu.Unlock()
	if !resumable {
		return d.reopenForRestart(path, size)
	}
	file, err := d.env.files.OpenExisting(path)
	if err != nil {
		return newError(CodePartFileMissing, err)
	}
	if info, err := file.Stat(); err != nil || info.Size() != size {
		_ = file.Close()
		return newError(CodePartFileMissing, fmt.Errorf("part file size differs from %d", size))
	}
	d.mu.Lock()
	d.file = file
	d.mu.Unlock()
	return nil
}

func (d *download) reopenForRestart(path string, size int64) error {
	file, err := d.env.files.OpenExisting(path)
	if errors.Is(err, fs.ErrNotExist) {
		file, err = d.env.files.CreateExclusive(path)
	}
	if err != nil {
		return classifyCreateError(err)
	}
	if err := file.Truncate(0); err != nil {
		_ = file.Close()
		return classifyDiskError(fmt.Errorf("reset part file: %w", err))
	}
	if err := preallocate(file, size); err != nil {
		_ = file.Close()
		return err
	}
	d.mu.Lock()
	d.file, d.streamed, d.segments = file, 0, nil
	if d.acceptRanges && d.size > 0 {
		d.segments = NewSegmentSet(d.size)
	}
	d.mu.Unlock()
	return nil
}
