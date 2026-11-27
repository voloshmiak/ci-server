package expiry

import (
	"context"
	"log/slog"
	"time"
)

type expireUseCase interface {
	Execute(ctx context.Context, now time.Time) (int, error)
}

const defaultInterval = 15 * time.Second

type Options struct {
	Interval time.Duration
	Logger   *slog.Logger
}

type Worker struct {
	uc     expireUseCase
	opts   Options
	logger *slog.Logger
}

func NewWorker(uc expireUseCase, opts Options) *Worker {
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
	w.logger.Info("starting expiry")

	ticker := time.NewTicker(w.opts.Interval)
	defer ticker.Stop()

	for {
		if ctx.Err() != nil {
			return nil
		}
		w.expire(ctx)

		select {
		case <-ctx.Done():
			w.logger.Info("stopping expiry")
			return nil
		case <-ticker.C:
		}
	}
}

func (w *Worker) expire(ctx context.Context) {
	n, err := w.uc.Execute(ctx, time.Now().UTC())
	if err != nil {
		w.logger.Error("expiry failed", "err", err)
		return
	}
	if n > 0 {
		w.logger.Info("expired workers", "count", n)
	}
}
