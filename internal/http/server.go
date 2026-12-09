package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

const (
	shutdownTimeout                  = 10 * time.Second
	readTimeout                      = 5 * time.Second
	writeTimeoutDisabledForStreaming = 0
	readHeaderTimeout                = 5 * time.Second
	timeoutBody                      = `{"error":"request timeout"}`
)

type Controller interface {
	Route() Route
}

type Server struct {
	srv    *http.Server
	api    *http.ServeMux
	logger *slog.Logger
}

type Route struct {
	Pattern string
	Handler http.Handler
	Timeout time.Duration
}

type Options struct {
	Port   string
	Logger *slog.Logger
	Static http.Handler
}

func New(opts Options) *Server {
	logger := opts.Logger
	if logger == nil {
		logger = discardLogger
	}
	api := http.NewServeMux()
	root := http.NewServeMux()
	api.HandleFunc("/", unknownAPIRoute)
	root.Handle("/api/", http.StripPrefix("/api", api))
	if opts.Static != nil {
		root.Handle("/", opts.Static)
	}

	return &Server{
		api: api,
		srv: &http.Server{
			Addr:              ":" + opts.Port,
			Handler:           Logging(logger)(root),
			ReadHeaderTimeout: readHeaderTimeout,
			ReadTimeout:       readTimeout,
			WriteTimeout:      writeTimeoutDisabledForStreaming,
		},
		logger: logger,
	}
}

func (s *Server) Register(controllers ...Controller) {
	for _, c := range controllers {
		r := c.Route()
		s.api.Handle(r.Pattern, withTimeout(r.Handler, r.Timeout))
	}
}

func (s *Server) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		s.logger.Info("starting server", "addr", s.srv.Addr)
		if err := s.srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		s.logger.Info("shutting down server")
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()
		if err := s.srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown http server: %w", err)
		}
		return nil
	}
}

func unknownAPIRoute(rw http.ResponseWriter, r *http.Request) {
	writeError(rw, r, http.StatusNotFound, "not found")
}

func withTimeout(h http.Handler, timeout time.Duration) http.Handler {
	if timeout <= 0 {
		return h
	}
	return http.TimeoutHandler(h, timeout, timeoutBody)
}
