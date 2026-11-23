package usecase

import (
	"context"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type Heartbeat struct {
	tx TransactionProvider
}

func NewHeartbeat(tx TransactionProvider) *Heartbeat {
	return &Heartbeat{tx: tx}
}

type BuildReport struct {
	BuildID  uuid.UUID
	WorkerID string
}

func (h *Heartbeat) Execute(ctx context.Context, report BuildReport) error {
	return h.tx.Transact(ctx, func(a Adapters) error {
		_, err := a.Builds.UpdateByID(ctx, report.BuildID, func(b *build.Build) error {
			return b.Heartbeat(report.WorkerID, time.Now().UTC())
		})
		return err
	})
}
