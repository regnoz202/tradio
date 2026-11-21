//go:build windows

package engine

import "syscall"

func isWindowsDiskFull(errno syscall.Errno) bool {
	return errno == windowsErrorDiskFull || errno == windowsErrorHandleDiskFull
}
