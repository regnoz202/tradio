package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

func (d *download) run(ctx context.Context) error {
	if err := d.prepare(ctx); err != nil {
		return err
	}
	defer d.closeFile()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	d.transitionIf(StatusProbing, StatusDownloading)
	if err := d.transfer(ctx); err != nil {
		return err
	}
	return d.complete()
}

func (d *download) transitionIf(from, to Status) {
	d.mu.Lock()
	changed := d.status == from
	if changed {
		d.status = to
	}
	d.mu.Unlock()
	if changed {
		d.env.statusChanged(d)
	}
}

func (d *download) transfer(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	d.mu.Lock()
	d.workers = make(map[int]*workerInfo)
	d.speed = NewSpeedMeter(d.env.clock.Now())
	d.streamDone = false
	ranged := d.segments != nil
	count := 1
	if ranged {
		count = d.maxConnections
	}
	d.mu.Unlock()
	stopPersist := d.startPersistLoop(runCtx)
	fatal := d.runWorkers(runCtx, cancel, ranged, count)
	stopPersist()
	return d.transferOutcome(ctx, fatal, ranged)
}

func (d *download) runWorkers(ctx context.Context, cancel context.CancelFunc, ranged bool, count int) error {
	var (
		wg    sync.WaitGroup
		once  sync.Once
		fatal error
	)
	for i := 0; i < count; i++ {
		w := d.newWorker()
		wg.Add(1)
		go func() {
			defer wg.Done()
			var err error
			if ranged {
				err = w.run(ctx)
			} else {
				err = w.runStream(ctx)
			}
			var exhausted *exhaustedError
			if err != nil && !errors.As(err, &exhausted) && ctx.Err() == nil {
				once.Do(func() { fatal = err; cancel() })
			}
		}()
	}
	wg.Wait()
	return fatal
}

func (d *download) transferOutcome(ctx context.Context, fatal error, ranged bool) error {
	if fatal != nil {
		return fatal
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	finished := d.streamDone
	if ranged {
		finished = d.segments.Done()
	}
	if finished {
		return nil
	}
	lastErr := d.lastErr
	if lastErr == nil {
		lastErr = errAllWorkersStopped
	}
	return newError(CodeOf(lastErr), fmt.Errorf("%w: %w", errAllWorkersStopped, lastErr))
}

func (d *download) startPersistLoop(ctx context.Context) func() {
	stop := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(d.env.persistInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := d.persist(); err != nil {
					d.env.logger.Warn("persist download", "id", d.id, "error", err)
				}
			case <-stop:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() {
		close(stop)
		<-stopped
	}
}

func (d *download) closeFile() {
	d.mu.Lock()
	file := d.file
	d.file = nil
	d.mu.Unlock()
	if file == nil {
		return
	}
	if err := file.Sync(); err != nil {
		d.env.logger.Warn("sync part file", "id", d.id, "error", err)
	}
	if err := file.Close(); err != nil {
		d.env.logger.Warn("close part file", "id", d.id, "error", err)
	}
}

func (d *download) complete() error {
	d.mu.Lock()
	if d.segments != nil && (!d.segments.Done() || d.segments.Downloaded() != d.size) {
		d.mu.Unlock()
		return newError(CodeFileSystem, errors.New("segments incomplete at completion"))
	}
	file, dir, name, size, ranged := d.file, d.directory, d.fileName, d.size, d.segments != nil
	d.file = nil
	d.mu.Unlock()
	if err := finalizeFile(file, size, ranged); err != nil {
		return err
	}
	finalName, err := moveToFinalName(dir, name+PartFileSuffix, name)
	if err != nil {
		return classifyDiskError(fmt.Errorf("move to final name: %w", err))
	}
	d.mu.Lock()
	d.fileName = finalName
	d.completedAt = d.env.clock.Now()
	d.mu.Unlock()
	return nil
}

func finalizeFile(file WriteAtSyncCloser, size int64, ranged bool) error {
	if !ranged && size >= 0 {
		if err := file.Truncate(size); err != nil {
			_ = file.Close()
			return classifyDiskError(fmt.Errorf("truncate part file: %w", err))
		}
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return classifyDiskError(fmt.Errorf("sync part file: %w", err))
	}
	if err := file.Close(); err != nil {
		return classifyDiskError(fmt.Errorf("close part file: %w", err))
	}
	return nil
}
