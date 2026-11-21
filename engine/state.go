package engine

import "fmt"

type Status string

const (
	StatusQueued      Status = "queued"
	StatusProbing     Status = "probing"
	StatusDownloading Status = "downloading"
	StatusPaused      Status = "paused"
	StatusCompleted   Status = "completed"
	StatusFailed      Status = "failed"
	StatusCanceled    Status = "canceled"
)

var AllStatuses = []Status{
	StatusQueued, StatusProbing, StatusDownloading, StatusPaused,
	StatusCompleted, StatusFailed, StatusCanceled,
}

var allowedTransitions = map[Status][]Status{
	StatusQueued:      {StatusProbing, StatusPaused, StatusCanceled},
	StatusProbing:     {StatusDownloading, StatusFailed, StatusPaused, StatusCanceled},
	StatusDownloading: {StatusCompleted, StatusFailed, StatusPaused, StatusCanceled},
	StatusPaused:      {StatusDownloading, StatusQueued, StatusCanceled},
	StatusFailed:      {StatusQueued, StatusCanceled},
	StatusCompleted:   {},
	StatusCanceled:    {},
}

func CanTransition(from, to Status) bool {
	for _, allowed := range allowedTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

func checkTransition(from, to Status) error {
	if !CanTransition(from, to) {
		return fmt.Errorf("%w: %s to %s", ErrInvalidTransition, from, to)
	}
	return nil
}

func (s Status) Running() bool {
	return s == StatusProbing || s == StatusDownloading
}
