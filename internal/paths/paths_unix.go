//go:build !windows

package paths

import (
	"fmt"
	"path/filepath"
	"runtime"

	"golang.org/x/sys/unix"
)

func downloadsDir() string {
	home := homeDir()
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, "Downloads")
	}
	return xdgDownloadDir(home)
}

func FreeSpace(dir string) (int64, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(dir, &stat); err != nil {
		return 0, fmt.Errorf("query free space: %w", err)
	}
	return int64(stat.Bavail) * int64(stat.Bsize), nil
}
