package worker

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const (
	workdirPattern      = "ci-build-*"
	sessionCloseTimeout = 30 * time.Second
	shutdownReason      = "worker shutting down"
)

type execution struct {
	w          *Worker
	assignment usecase.Assignment
	cancel     context.CancelFunc
	leaseLost  atomic.Bool
}

func (w *Worker) execute(ctx context.Context, assignment usecase.Assignment) {
	logger := w.logger.With("build", assignment.BuildID)

	workdir, err := os.MkdirTemp("", workdirPattern)
	if err != nil {
		logger.Error("create workdir", "err", err)
		w.finish(ctx, assignment, err)
		return
	}
	defer func() {
		if err := os.RemoveAll(workdir); err != nil {
			logger.Error("remove workdir", "err", err)
		}
	}()

	buildCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ex := &execution{w: w, assignment: assignment, cancel: cancel}

	stopHeartbeat := ex.startHeartbeat(buildCtx)
	sink := newLogSink(w.scheduler, assignment.BuildID, w.opts.ID, w.opts.LogFlushEvery, logger, ex.loseLease)

	env := &pipeline.Env{
		Log:     pipeline.NewLimitWriter(sink, build.MaxLogBytes),
		Runner:  w.runner,
		Git:     w.git,
		Workdir: workdir,
		Project: assignment.Project,
		Deps:    assignment.Deps,
	}
	runErr := pipeline.Default(ex.reportStep, w.opts.BuildLimit).Execute(buildCtx, env)

	if env.Session != nil {
		if err := closeSession(ctx, env.Session); err != nil {
			logger.Error("close build session", "err", err)
		}
	}
	stopHeartbeat()
	sink.Close()

	if ex.leaseLost.Load() {
		logger.Warn("lease lost, build abandoned")
		return
	}
	if runErr != nil && ctx.Err() != nil {
		runErr = errors.New(shutdownReason)
	}
	w.finish(ctx, assignment, runErr)
}

func closeSession(ctx context.Context, session pipeline.Session) error {
	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sessionCloseTimeout)
	defer cancel()
	return session.Close(closeCtx)
}

func (w *Worker) finish(ctx context.Context, assignment usecase.Assignment, runErr error) {
	in := usecase.FinishInput{BuildID: assignment.BuildID, WorkerID: w.opts.ID, Success: runErr == nil}
	if runErr != nil {
		in.Reason = runErr.Error()
	}
	settled := context.WithoutCancel(ctx)
	for attempt := 1; ; attempt++ {
		err := w.sendFinish(settled, in)
		switch {
		case err == nil:
			return
		case errors.Is(err, build.ErrLeaseLost):
			w.logger.Warn("lease lost before finish", "build", assignment.BuildID)
			return
		case attempt == finishAttempts:
			w.logger.Error("finish build", "build", assignment.BuildID, "attempts", attempt, "err", err)
			return
		}
		w.logger.Warn("finish build failed, retrying", "build", assignment.BuildID, "attempt", attempt, "err", err)
		pause(settled, w.opts.FinishRetryEvery)
	}
}

func (w *Worker) sendFinish(ctx context.Context, in usecase.FinishInput) error {
	finishCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	return w.scheduler.Finish(finishCtx, in)
}

func (ex *execution) loseLease() {
	ex.leaseLost.Store(true)
	ex.cancel()
}

func (ex *execution) reportStep(ev pipeline.StepEvent) {
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	err := ex.w.scheduler.ReportStep(ctx, usecase.StepInput{
		BuildID:  ex.assignment.BuildID,
		WorkerID: ex.w.opts.ID,
		Step: build.Step{
			Name:      ev.Name,
			Status:    ev.Status,
			StartedAt: ev.StartedAt,
			Duration:  ev.Duration,
		},
	})
	switch {
	case errors.Is(err, build.ErrLeaseLost):
		ex.loseLease()
	case err != nil:
		ex.w.logger.Warn("report step", "build", ex.assignment.BuildID, "step", ev.Name, "err", err)
	}
}

func (ex *execution) startHeartbeat(parent context.Context) (stop func()) {
	ctx, cancel := context.WithCancel(parent)
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(ex.w.opts.HeartbeatEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				ex.heartbeat(ctx)
			}
		}
	})
	return func() {
		cancel()
		wg.Wait()
	}
}

func (ex *execution) heartbeat(ctx context.Context) {
	callCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	err := ex.w.scheduler.Heartbeat(callCtx, usecase.BuildReport{BuildID: ex.assignment.BuildID, WorkerID: ex.w.opts.ID})
	switch {
	case errors.Is(err, build.ErrLeaseLost):
		ex.loseLease()
	case err != nil && ctx.Err() == nil:
		ex.w.logger.Warn("send heartbeat", "build", ex.assignment.BuildID, "err", err)
	}
}
