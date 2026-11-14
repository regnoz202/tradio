package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrRelocating = errors.New("downloads are being moved")
	linkFile      = os.Link
	renameFile    = os.Rename
)

type RelocateResult struct {
	Moved  int
	Failed []DownloadID
}

func IsWithin(dir, root string) bool {
	rel, err := filepath.Rel(filepath.Clean(root), filepath.Clean(dir))
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (m *Manager) Relocate(ctx context.Context, oldRoot, newRoot string) (RelocateResult, error) {
	oldRoot, newRoot = filepath.Clean(oldRoot), filepath.Clean(newRoot)
	if oldRoot == newRoot {
		return RelocateResult{}, nil
	}
	targets, resume, err := m.beginRelocation(oldRoot)
	if err != nil {
		return RelocateResult{}, err
	}
	defer m.endRelocation(resume)
	for _, d := range targets {
		m.waitDone(d.doneChannel())
	}
	result := RelocateResult{}
	oldDirs := map[string]bool{}
	for _, d := range targets {
		oldDirs[d.directoryValue()] = true
		if err := m.relocateOne(ctx, d, oldRoot, newRoot); err != nil {
			m.env.logger.Warn("move download", "id", d.id, "error", err)
			result.Failed = append(result.Failed, d.id)
			continue
		}
		result.Moved++
	}
	removeEmptyDirs(oldDirs, oldRoot)
	return result, nil
}

func (m *Manager) beginRelocation(oldRoot string) ([]*download, []*download, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, nil, ErrShutdown
	}
	if m.relocating {
		return nil, nil, ErrRelocating
	}
	m.relocating = true
	var targets, resume []*download
	for _, d := range m.downloads {
		if !IsWithin(d.directoryValue(), oldRoot) {
			continue
		}
		targets = append(targets, d)
		if d.statusValue().Running() && m.pauseLocked(d) == nil {
			resume = append(resume, d)
		}
	}
	return targets, resume, nil
}

func (m *Manager) endRelocation(resume []*download) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.relocating = false
	for _, d := range resume {
		if d.statusValue() == StatusPaused {
			_ = m.resumeLocked(d)
		}
	}
	m.scheduleLocked()
}

func (d *download) directoryValue() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.directory
}

func (m *Manager) relocateOne(ctx context.Context, d *download, oldRoot, newRoot string) error {
	d.mu.Lock()
	dir, name, status, prepared := d.directory, d.fileName, d.status, d.prepared
	d.mu.Unlock()
	rel, err := filepath.Rel(oldRoot, dir)
	if err != nil {
		return fmt.Errorf("relative path: %w", err)
	}
	newDir := filepath.Join(newRoot, rel)
	newName := name
	switch {
	case status == StatusCompleted:
		newName, err = relocateFile(ctx, dir, newDir, name, "")
	case prepared:
		newName, err = relocateFile(ctx, dir, newDir, name, PartFileSuffix)
	}
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.directory, d.fileName = newDir, newName
	saved := d.savedLocked()
	d.mu.Unlock()
	if err := m.saveRelocated(d, saved); err != nil {
		return err
	}
	m.publishStatus(d)
	return nil
}

func (m *Manager) saveRelocated(d *download, saved SavedDownload) error {
	if saved.Status != StatusCompleted {
		return d.persist()
	}
	if err := m.env.history.Remove(d.id); err != nil {
		return fmt.Errorf("update history: %w", err)
	}
	if err := m.env.history.Append(saved); err != nil {
		return fmt.Errorf("update history: %w", err)
	}
	return nil
}

func relocateFile(ctx context.Context, oldDir, newDir, name, suffix string) (string, error) {
	src := filepath.Join(oldDir, name+suffix)
	if !pathExists(src) {
		return name, nil
	}
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		return "", newError(CodeDestinationNotWritable, fmt.Errorf("create folder: %w", err))
	}
	taken := map[string]bool{}
	for i := 0; i < maxNameCandidates; i++ {
		candidate := UniqueFileName(name, func(n string) bool {
			return taken[n] || pathExists(filepath.Join(newDir, n)) || pathExists(filepath.Join(newDir, n+PartFileSuffix))
		})
		err := moveFile(ctx, src, filepath.Join(newDir, candidate+suffix))
		if err == nil {
			return candidate, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		taken[candidate] = true
	}
	return "", errors.New("no free file name in the new folder")
}

func moveFile(ctx context.Context, src, dst string) error {
	if err := linkFile(src, dst); err == nil {
		return os.Remove(src)
	} else if errors.Is(err, fs.ErrExist) {
		return err
	}
	if pathExists(dst) {
		return fs.ErrExist
	}
	if err := renameFile(src, dst); err == nil {
		return nil
	}
	return copyThenRemove(ctx, src, dst)
}

func copyThenRemove(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create destination: %w", err)
	}
	if err := copyAndSync(ctx, out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(dst)
		return classifyDiskError(fmt.Errorf("close destination: %w", err))
	}
	if err := sameSize(src, dst); err != nil {
		_ = os.Remove(dst)
		return err
	}
	_ = in.Close()
	return os.Remove(src)
}

func copyAndSync(ctx context.Context, out *os.File, in io.Reader) error {
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := in.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return classifyDiskError(fmt.Errorf("copy file: %w", err))
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return fmt.Errorf("read source: %w", readErr)
		}
	}
	if err := out.Sync(); err != nil {
		return classifyDiskError(fmt.Errorf("sync destination: %w", err))
	}
	return nil
}

func sameSize(a, b string) error {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	if errA != nil || errB != nil || infoA.Size() != infoB.Size() {
		return newError(CodeFileSystem, errors.New("copied file size differs from the original"))
	}
	return nil
}

func removeEmptyDirs(dirs map[string]bool, root string) {
	for dir := range dirs {
		for current := dir; IsWithin(current, root); current = filepath.Dir(current) {
			if os.Remove(current) != nil || current == root {
				break
			}
		}
	}
}
