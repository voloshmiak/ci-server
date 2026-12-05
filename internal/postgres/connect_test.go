package postgres

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestConnectGivesUpAfterWait(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	started := time.Now()
	db, err := Connect(t.Context(), "postgres://ci:ci@127.0.0.1:1/ci?sslmode=disable", logger, 1500*time.Millisecond)
	if err == nil {
		_ = db.Close()
		t.Fatal("Connect() error = nil, want error")
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("Connect() took %v, want it bounded by wait", elapsed)
	}
}

func TestConnectStopsOnCanceledContext(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(300*time.Millisecond, cancel)
	started := time.Now()
	if _, err := Connect(ctx, "postgres://ci:ci@127.0.0.1:1/ci?sslmode=disable", logger, time.Minute); err == nil {
		t.Fatal("Connect() error = nil, want error")
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("Connect() took %v, want it to stop on cancel", elapsed)
	}
}
