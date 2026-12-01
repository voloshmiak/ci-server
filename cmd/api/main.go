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
	"time"

	"github.com/joho/godotenv"

	"github.com/voloshmiak/ci-server/internal/config"
	"github.com/voloshmiak/ci-server/internal/docs/api"
	apihttp "github.com/voloshmiak/ci-server/internal/http"
	"github.com/voloshmiak/ci-server/internal/lifecycle"
	"github.com/voloshmiak/ci-server/internal/postgres"
	"github.com/voloshmiak/ci-server/internal/schedulerclient"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const dbConnectTimeout = 10 * time.Second

type appConfig struct {
	Postgres        config.Postgres
	HTTP            config.HTTP
	SchedulerClient config.SchedulerClient
	Static          config.Static
}

type graphReader struct {
	*postgres.Projects
	*postgres.Builds
	*postgres.StatsTree
}

type productReader struct {
	*postgres.Products
	*postgres.StatsTree
}

type projectActivity struct {
	*postgres.Builds
	*postgres.StatsTree
}

// @title           Flocci API
// @version         0.1.0
// @BasePath        /api

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("api stopped", "err", err)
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
	products := postgres.NewProducts(db)
	builds := postgres.NewBuilds(db)
	statsTree := postgres.NewStatsTree(db)
	tx := postgres.NewTransactionProvider(db)
	scheduler := schedulerclient.New(cfg.SchedulerClient.URL, &http.Client{})
	listener := postgres.NewListener(cfg.Postgres.DSN(), logger)

	createProduct := usecase.NewCreateProduct(tx)
	listProducts := usecase.NewListProducts(productReader{products, statsTree})
	createProject := usecase.NewCreateProject(tx)
	setDependencies := usecase.NewSetDependencies(tx)
	deleteProject := usecase.NewDeleteProject(tx)
	fetchGraph := usecase.NewFetchGraph(graphReader{projects, builds, statsTree})
	fetchProject := usecase.NewFetchProject(projects, projectActivity{builds, statsTree})
	fetchStats := usecase.NewFetchStats(statsTree)
	fetchBuild := usecase.NewFetchBuild(builds)
	readLog := usecase.NewReadLog(builds)

	server := apihttp.New(apihttp.Options{
		Port:   cfg.HTTP.Port,
		Logger: logger,
		Static: apihttp.NewStatic(cfg.Static.Dir),
	})
	server.Register(
		apihttp.NewAPIDocs(),
		apihttp.NewAPIOpenAPI(api.SwaggerInfoapi.ReadDoc()),
		apihttp.NewHealth(),
		apihttp.NewListProducts(listProducts),
		apihttp.NewCreateProduct(createProduct),
		apihttp.NewFetchGraph(fetchGraph),
		apihttp.NewCreateProject(createProject),
		apihttp.NewFetchProject(fetchProject),
		apihttp.NewDeleteProject(deleteProject),
		apihttp.NewSetDependencies(setDependencies),
		apihttp.NewTriggerRun(scheduler),
		apihttp.NewFetchStats(fetchStats),
		apihttp.NewFetchBuild(fetchBuild),
		apihttp.NewReadLog(readLog),
		apihttp.NewBuildEvents(listener, fetchBuild),
		apihttp.NewLogStream(listener, readLog),
	)

	return lifecycle.Run(ctx, server, listener)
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
