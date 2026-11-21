//go:build !windows

package engine

import "syscall"

func isWindowsDiskFull(syscall.Errno) bool { return false }
