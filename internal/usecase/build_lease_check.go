package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

func requireLease(ctx context.Context, a Adapters, buildID uuid.UUID, workerID string) error {
	_, err := a.Builds.UpdateByID(ctx, buildID, func(b *build.Build) error {
		if b.Status() != build.StatusRunning || b.WorkerID() != workerID {
			return build.ErrLeaseLost
		}
		return nil
	})
	return err
}
