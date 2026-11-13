package engine

import (
	"errors"
	"syscall"
)

const (
	windowsErrorHandleDiskFull syscall.Errno = 39
	windowsErrorDiskFull       syscall.Errno = 112
)

func isDiskFull(err error) bool {
	if errors.Is(err, syscall.ENOSPC) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) && isWindowsDiskFull(errno) {
		return true
	}
	return false
}

func isPermissionError(err error) bool {
	return errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EROFS)
}
