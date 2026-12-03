package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const (
	retryPause      = time.Second
	emptyLeasePause = 100 * time.Millisecond
	finishAttempts  = 3
)

type schedulerAPI interface {
	Lease(ctx context.Context, workerID string) (*usecase.Assignment, error)
	Heartbeat(ctx context.Context, report usecase.BuildReport) error
	AppendLog(ctx context.Context, in usecase.LogInput) error
	ReportStep(ctx context.Context, in usecase.StepInput) error
	Finish(ctx context.Context, in usecase.FinishInput) error
}

type Options struct {
	ID               string
	Slots            int
	BuildLimit       time.Duration
	HeartbeatEvery   time.Duration
	LogFlushEvery    time.Duration
	FinishRetryEvery time.Duration
	Logger           *slog.Logger
}

type Worker struct {
	opts      Options
	scheduler schedulerAPI
	runner    pipeline.Runner
	git       pipeline.Git
	logger    *slog.Logger
}

func New(opts Options, scheduler schedulerAPI, r pipeline.Runner, g pipeline.Git) *Worker {
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	if opts.FinishRetryEvery <= 0 {
		opts.FinishRetryEvery = retryPause
	}
	return &Worker{opts: opts, scheduler: scheduler, runner: r, git: g, logger: logger}
}

var errInvalidOptions = errors.New("invalid worker options")

func (w *Worker) Run(ctx context.Context) error {
	o := w.opts
	if o.Slots <= 0 || o.BuildLimit <= 0 || o.HeartbeatEvery <= 0 || o.LogFlushEvery <= 0 {
		return fmt.Errorf("%w: slots, build limit, heartbeat and log flush interval must be positive", errInvalidOptions)
	}
	w.logger.Info("starting worker", "id", w.opts.ID, "slots", w.opts.Slots)

	var wg sync.WaitGroup
	for range w.opts.Slots {
		wg.Go(func() { w.runSlot(ctx) })
	}
	wg.Wait()

	w.logger.Info("worker stopped")
	return nil
}

func (w *Worker) runSlot(ctx context.Context) {
	for ctx.Err() == nil {
		leasedAt := time.Now()
		assignment, err := w.scheduler.Lease(ctx, w.opts.ID)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			w.logger.Error("lease build", "err", err)
			pause(ctx, retryPause)
			continue
		}
		if assignment == nil {
			if time.Since(leasedAt) < emptyLeasePause {
				pause(ctx, emptyLeasePause)
			}
			continue
		}
		w.execute(ctx, *assignment)
	}
}

func pause(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
