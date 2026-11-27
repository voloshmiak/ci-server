package poll

import (
	"context"
	"log/slog"
	"time"
)

type pollUseCase interface {
	Execute(ctx context.Context) error
}

const (
	defaultInterval = 60 * time.Second
	tickBudget      = 5
)

type Options struct {
	Interval time.Duration
	Logger   *slog.Logger
}

type Worker struct {
	uc     pollUseCase
	opts   Options
	logger *slog.Logger
}

func NewWorker(uc pollUseCase, opts Options) *Worker {
	if opts.Interval <= 0 {
		opts.Interval = defaultInterval
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Worker{uc: uc, opts: opts, logger: logger}
}

func (w *Worker) Run(ctx context.Context) error {
	w.logger.Info("starting poll")

	ticker := time.NewTicker(w.opts.Interval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return nil
		}
		w.tick(ctx)

		select {
		case <-ctx.Done():
			w.logger.Info("stopping poll")
			return nil
		case <-ticker.C:
		}
	}
}

func (w *Worker) tick(ctx context.Context) {
	tickCtx, cancel := context.WithTimeout(ctx, w.opts.Interval*tickBudget)
	defer cancel()
	if err := w.uc.Execute(tickCtx); err != nil {
		w.logger.Error("poll failed", "err", err)
	}
}
