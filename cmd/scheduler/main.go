package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"

	"github.com/voloshmiak/ci-server/examples/welcome"
	"github.com/voloshmiak/ci-server/internal/config"
	"github.com/voloshmiak/ci-server/internal/docs/scheduler"
	"github.com/voloshmiak/ci-server/internal/expiry"
	"github.com/voloshmiak/ci-server/internal/gitcli"
	"github.com/voloshmiak/ci-server/internal/http"
	"github.com/voloshmiak/ci-server/internal/lifecycle"
	"github.com/voloshmiak/ci-server/internal/poll"
	"github.com/voloshmiak/ci-server/internal/postgres"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const dbConnectTimeout = 10 * time.Second

type appConfig struct {
	Postgres  config.Postgres
	HTTP      config.HTTP
	Scheduler config.Scheduler
	Poll      config.Poll
	Seed      config.Seed
}

// @title           Flocci Scheduler API
// @version         0.1.0
// @BasePath        /api

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("scheduler stopped", "err", err)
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pingCtx, cancel := context.WithTimeout(ctx, dbConnectTimeout)
	defer cancel()
	db, err := postgres.New(pingCtx, cfg.Postgres.DSN(), logger)
	if err != nil {
		return fmt.Errorf("connect to postgres: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("close postgres", "err", err)
		}
	}()

	if err = db.Migrate(ctx); err != nil {
		return fmt.Errorf("run migrations: %w", err)
	}

	projects := postgres.NewProjects(db)
	builds := postgres.NewBuilds(db)
	tx := postgres.NewTransactionProvider(db)
	git := gitcli.New()
	coord := usecase.NewCoordinator()

	triggerRun := usecase.NewTriggerRun(tx, projects, git, coord)
	leaseBuild := usecase.NewLeaseBuild(tx, coord)
	heartbeat := usecase.NewHeartbeat(tx)
	appendLog := usecase.NewAppendLog(tx)
	reportStep := usecase.NewReportStep(tx)
	finishBuild := usecase.NewFinishBuild(tx, coord)
	expireWorkers := usecase.NewExpireWorkers(tx, coord, cfg.Scheduler.WorkerTimeout)
	pollRepositories := usecase.NewPollRepositories(projects, git, triggerRun, tx)
	setDependencies := usecase.NewSetDependencies(tx)

	if cfg.Seed.Enabled {
		seedWelcome := usecase.NewSeedWelcome(tx, setDependencies, triggerRun, builds, git)
		err = seedWelcome.Execute(ctx, usecase.SeedInput{Source: welcome.FS, RepoDir: cfg.Seed.RepoDir})
		if err != nil {
			logger.Error("seed welcome product", "err", err)
		}
	}

	server := http.New(http.Options{Port: cfg.HTTP.Port, Logger: logger})
	server.Register(
		http.NewSchedulerDocs(),
		http.NewSchedulerOpenAPI(scheduler.SwaggerInfoscheduler.ReadDoc()),
		http.NewHealth(),
		http.NewCreateRun(triggerRun),
		http.NewLeaseBuild(leaseBuild, http.LeaseOptions{Wait: cfg.Scheduler.LeaseWait}),
		http.NewHeartbeat(heartbeat),
		http.NewAppendLog(appendLog),
		http.NewReportStep(reportStep),
		http.NewFinishBuild(finishBuild),
	)

	pollWorker := poll.NewWorker(pollRepositories, poll.Options{Interval: cfg.Poll.Interval, Logger: logger})
	expiryWorker := expiry.NewWorker(expireWorkers, expiry.Options{Interval: cfg.Scheduler.ExpiryInterval, Logger: logger})

	return lifecycle.Run(ctx, server, pollWorker, expiryWorker)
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
