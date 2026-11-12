package project

import "errors"

var (
	ErrValidation        = errors.New("validation failed")
	ErrNotFound          = errors.New("project not found")
	ErrNameTaken         = errors.New("project name already exists")
	ErrHasDependents     = errors.New("project has dependents")
	ErrBuildActive       = errors.New("project has an active build")
	ErrUnknownDependency = errors.New("unknown dependency")
)

type ValidationError struct{ msg string }

func NewValidationError(msg string) error {
	return &ValidationError{msg: msg}
}

func (e *ValidationError) Error() string { return e.msg }

func (e *ValidationError) Is(target error) bool { return target == ErrValidation }
