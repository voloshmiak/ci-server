package config

import (
	"net"
	"net/url"
	"time"

	"github.com/caarlos0/env/v6"
)

type Postgres struct {
	Host     string `env:"POSTGRES_HOST,required"`
	Port     string `env:"POSTGRES_PORT" envDefault:"5432"`
	Database string `env:"POSTGRES_DATABASE,required"`
	User     string `env:"POSTGRES_USER,required"`
	Password string `env:"POSTGRES_PASSWORD,required"`
	SSLMode  string `env:"POSTGRES_SSLMODE" envDefault:"disable"`
}

func (p Postgres) DSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(p.User, p.Password),
		Host:     net.JoinHostPort(p.Host, p.Port),
		Path:     p.Database,
		RawQuery: url.Values{"sslmode": {p.SSLMode}}.Encode(),
	}
	return u.String()
}

type HTTP struct {
	Port string `env:"HTTP_PORT" envDefault:"8080"`
}

type Scheduler struct {
	LeaseWait      time.Duration `env:"SCHEDULER_LEASE_WAIT" envDefault:"25s"`
	WorkerTimeout  time.Duration `env:"SCHEDULER_WORKER_TIMEOUT" envDefault:"60s"`
	ExpiryInterval time.Duration `env:"SCHEDULER_EXPIRY_INTERVAL" envDefault:"15s"`
}

type SchedulerClient struct {
	URL string `env:"SCHEDULER_URL,required"`
}

type Worker struct {
	ID             string        `env:"WORKER_ID"`
	Slots          int           `env:"WORKER_SLOTS" envDefault:"2"`
	BuildLimit     time.Duration `env:"WORKER_BUILD_LIMIT" envDefault:"10m"`
	HeartbeatEvery time.Duration `env:"WORKER_HEARTBEAT_EVERY" envDefault:"15s"`
	LogFlushEvery  time.Duration `env:"WORKER_LOG_FLUSH_EVERY" envDefault:"300ms"`
}

type Static struct {
	Dir string `env:"STATIC_DIR" envDefault:"web/dist"`
}

type Poll struct {
	Interval time.Duration `env:"POLL_INTERVAL" envDefault:"60s"`
}

type Seed struct {
	Enabled bool   `env:"SEED_ENABLED" envDefault:"true"`
	RepoDir string `env:"SEED_REPO_DIR" envDefault:"/repos"`
}

func Load[T any]() (*T, error) {
	cfg := new(T)
	if err := env.Parse(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}
