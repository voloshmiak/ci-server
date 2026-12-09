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
	cihttp "github.com/voloshmiak/ci-server/internal/http"
	"github.com/voloshmiak/ci-server/internal/lifecycle"
	"github.com/voloshmiak/ci-server/internal/postgres"
	"github.com/voloshmiak/ci-server/internal/schedulerclient"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const dbConnectWait = 60 * time.Second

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

	db, err := postgres.Connect(ctx, cfg.Postgres.DSN(), logger, dbConnectWait)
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

	server := cihttp.New(cihttp.Options{
		Port:   cfg.HTTP.Port,
		Logger: logger,
		Static: cihttp.NewStatic(cfg.Static.Dir),
	})
	server.Register(
		cihttp.NewAPIDocs(),
		cihttp.NewAPIOpenAPI(api.SwaggerInfoapi.ReadDoc()),
		cihttp.NewHealth(),
		cihttp.NewListProducts(listProducts),
		cihttp.NewCreateProduct(createProduct),
		cihttp.NewFetchGraph(fetchGraph),
		cihttp.NewCreateProject(createProject),
		cihttp.NewFetchProject(fetchProject),
		cihttp.NewDeleteProject(deleteProject),
		cihttp.NewSetDependencies(setDependencies),
		cihttp.NewTriggerRun(scheduler),
		cihttp.NewFetchStats(fetchStats),
		cihttp.NewFetchBuild(fetchBuild),
		cihttp.NewReadLog(readLog),
		cihttp.NewBuildEvents(listener, fetchBuild),
		cihttp.NewLogStream(listener, readLog),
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
