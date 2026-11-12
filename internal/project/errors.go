package project

import (
	"errors"
	"strings"
)

var (
	ErrValidation        = errors.New("validation failed")
	ErrNotFound          = errors.New("project not found")
	ErrNameTaken         = errors.New("project name already exists")
	ErrHasDependents     = errors.New("project has dependents")
	ErrBuildActive       = errors.New("project has an active build")
	ErrUnknownDependency = errors.New("unknown dependency")
	ErrCycle             = errors.New("dependency cycle")
)

type ValidationError struct{ msg string }

func NewValidationError(msg string) error {
	return &ValidationError{msg: msg}
}

func (e *ValidationError) Error() string { return e.msg }

func (e *ValidationError) Is(target error) bool { return target == ErrValidation }

type CycleError struct{ Names []Name }

func (e *CycleError) Error() string {
	parts := make([]string, len(e.Names))
	for i, n := range e.Names {
		parts[i] = n.String()
	}
	return ErrCycle.Error() + ": " + strings.Join(parts, " -> ")
}

func (e *CycleError) Is(target error) bool { return target == ErrCycle }
