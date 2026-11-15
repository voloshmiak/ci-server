package build

import "errors"

var (
	ErrNotFound          = errors.New("build not found")
	ErrLeaseLost         = errors.New("build lease lost")
	ErrInvalidTransition = errors.New("invalid build status transition")
	ErrUnknownStatus     = errors.New("unknown build status")
)
