package pipeline

import (
	"context"
	"errors"
	"fmt"
	"time"
)

const (
	StatusRunning = "running"
	StatusSuccess = "success"
	StatusFailed  = "failed"

	loggedDurationPrecision = 10 * time.Millisecond
)

var ErrTimeout = errors.New("build timed out")

type StepEvent struct {
	Name      string
	Status    string
	StartedAt time.Time
	Duration  time.Duration
}

type decorator struct {
	Step
	execute func(ctx context.Context, env *Env) error
}

func (d decorator) Execute(ctx context.Context, env *Env) error {
	return d.execute(ctx, env)
}

func WithTimeout(step Step, limit time.Duration) Step {
	return decorator{Step: step, execute: func(ctx context.Context, env *Env) error {
		limited, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		err := step.Execute(limited, env)
		if err != nil && ctx.Err() == nil && errors.Is(limited.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w after %s: %w", ErrTimeout, limit, err)
		}
		return err
	}}
}

func WithLogging(step Step) Step {
	return decorator{Step: step, execute: func(ctx context.Context, env *Env) error {
		started := time.Now()
		_, _ = fmt.Fprintf(env.Log, "==> %s\n", step.Name())
		err := step.Execute(ctx, env)
		elapsed := time.Since(started).Round(loggedDurationPrecision)
		if err != nil {
			_, _ = fmt.Fprintf(env.Log, "<== %s failed: %v\n", step.Name(), err)
			return err
		}
		_, _ = fmt.Fprintf(env.Log, "<== %s ok (%s)\n", step.Name(), elapsed)
		return nil
	}}
}

func WithReporting(step Step, report func(StepEvent)) Step {
	return decorator{Step: step, execute: func(ctx context.Context, env *Env) error {
		started := time.Now()
		report(StepEvent{Name: step.Name(), Status: StatusRunning, StartedAt: started})
		err := step.Execute(ctx, env)
		status := StatusSuccess
		if err != nil {
			status = StatusFailed
		}
		report(StepEvent{Name: step.Name(), Status: status, StartedAt: started, Duration: time.Since(started)})
		return err
	}}
}
