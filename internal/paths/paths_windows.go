//go:build windows

package paths

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func downloadsDir() string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	if err == nil && dir != "" {
		return dir
	}
	return filepath.Join(homeDir(), "Downloads")
}

func FreeSpace(dir string) (int64, error) {
	path, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, fmt.Errorf("encode path: %w", err)
	}
	var available, total, free uint64
	if err := windows.GetDiskFreeSpaceEx(path, &available, &total, &free); err != nil {
		return 0, fmt.Errorf("query free space: %w", err)
	}
	return int64(available), nil
}
