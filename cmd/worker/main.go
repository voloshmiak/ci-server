package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/joho/godotenv"

	"github.com/voloshmiak/ci-server/internal/config"
	"github.com/voloshmiak/ci-server/internal/docker"
	"github.com/voloshmiak/ci-server/internal/gitcli"
	"github.com/voloshmiak/ci-server/internal/lifecycle"
	"github.com/voloshmiak/ci-server/internal/schedulerclient"
	"github.com/voloshmiak/ci-server/internal/worker"
)

type appConfig struct {
	Worker          config.Worker
	SchedulerClient config.SchedulerClient
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("worker stopped", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	if err := loadDotEnv(logger); err != nil {
		return err
	}

	cfg, err := config.Load[appConfig]()
	if err != nil {
		return fmt.Errorf("load config (check env vars or .env): %w", err)
	}

	id, err := workerID(cfg.Worker)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runner, err := docker.NewRunner()
	if err != nil {
		return fmt.Errorf("create docker runner: %w", err)
	}

	scheduler := schedulerclient.New(cfg.SchedulerClient.URL, &http.Client{})

	w := worker.New(worker.Options{
		ID:             id,
		Slots:          cfg.Worker.Slots,
		BuildLimit:     cfg.Worker.BuildLimit,
		HeartbeatEvery: cfg.Worker.HeartbeatEvery,
		LogFlushEvery:  cfg.Worker.LogFlushEvery,
		Logger:         logger,
	}, scheduler, runner, gitcli.New())

	return lifecycle.Run(ctx, w)
}

func workerID(cfg config.Worker) (string, error) {
	if cfg.ID != "" {
		return cfg.ID, nil
	}
	host, err := os.Hostname()
	if err != nil {
		return "", fmt.Errorf("resolve worker id from hostname: %w", err)
	}
	return host, nil
}

func loadDotEnv(logger *slog.Logger) error {
	if err := godotenv.Load(".env"); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("parse .env: %w", err)
		}
		logger.Info("no .env file found, relying on environment variables")
	}
	return nil
}
