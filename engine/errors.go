package engine

import (
	"errors"
	"fmt"
	"strconv"
)

type Code string

const (
	CodeNone                   Code = ""
	CodeSourceChanged          Code = "source_changed"
	CodeDiskFull               Code = "disk_full"
	CodeDestinationNotWritable Code = "destination_not_writable"
	CodePartFileMissing        Code = "part_file_missing"
	CodeStateCorrupt           Code = "state_corrupt"
	CodeNetwork                Code = "network"
	CodeInvalidURL             Code = "invalid_url"
	CodeFileSystem             Code = "file_system"
	CodeHTTPPrefix             Code = "http_"
)

var (
	ErrInvalidTransition = errors.New("invalid status transition")
	ErrNotFound          = errors.New("download not found")
	ErrShutdown          = errors.New("manager is shut down")
)

type Error struct {
	Code   Code
	Status int
	Err    error
}

func (e *Error) Error() string {
	if e.Err == nil {
		return string(e.Code)
	}
	return fmt.Sprintf("%s: %v", e.Code, e.Err)
}

func (e *Error) Unwrap() error { return e.Err }

func newError(code Code, err error) *Error {
	return &Error{Code: code, Err: err}
}

func httpStatusError(status int) *Error {
	return &Error{
		Code:   CodeHTTPPrefix + Code(strconv.Itoa(status)),
		Status: status,
		Err:    fmt.Errorf("server responded with status %d", status),
	}
}

func CodeOf(err error) Code {
	if err == nil {
		return CodeNone
	}
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if isDiskFull(err) {
		return CodeDiskFull
	}
	return CodeNetwork
}
