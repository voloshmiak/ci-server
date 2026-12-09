package build

import "fmt"

type Status string

const (
	StatusQueued  Status = "queued"
	StatusRunning Status = "running"
	StatusSuccess Status = "success"
	StatusFailed  Status = "failed"
	StatusSkipped Status = "skipped"
)

type State interface {
	Status() Status
	Start() (State, error)
	Succeed() (State, error)
	Fail() (State, error)
	Skip() (State, error)
}

type invalid struct{}

func (invalid) Start() (State, error)   { return nil, ErrInvalidTransition }
func (invalid) Succeed() (State, error) { return nil, ErrInvalidTransition }
func (invalid) Fail() (State, error)    { return nil, ErrInvalidTransition }
func (invalid) Skip() (State, error)    { return nil, ErrInvalidTransition }

type queuedState struct{ invalid }

func (queuedState) Status() Status        { return StatusQueued }
func (queuedState) Start() (State, error) { return runningState{}, nil }
func (queuedState) Skip() (State, error)  { return skippedState{}, nil }

type runningState struct{ invalid }

func (runningState) Status() Status          { return StatusRunning }
func (runningState) Succeed() (State, error) { return successState{}, nil }
func (runningState) Fail() (State, error)    { return failedState{}, nil }

type successState struct{ invalid }

func (successState) Status() Status { return StatusSuccess }

type failedState struct{ invalid }

func (failedState) Status() Status { return StatusFailed }

type skippedState struct{ invalid }

func (skippedState) Status() Status { return StatusSkipped }

func ParseStatus(s Status) (State, error) {
	switch s {
	case StatusQueued:
		return queuedState{}, nil
	case StatusRunning:
		return runningState{}, nil
	case StatusSuccess:
		return successState{}, nil
	case StatusFailed:
		return failedState{}, nil
	case StatusSkipped:
		return skippedState{}, nil
	}
	return nil, fmt.Errorf("%w: %q", ErrUnknownStatus, string(s))
}
