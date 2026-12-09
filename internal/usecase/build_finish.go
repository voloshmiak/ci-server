package usecase

import (
	"context"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type FinishBuild struct {
	tx    TransactionProvider
	coord *Coordinator
}

func NewFinishBuild(tx TransactionProvider, coord *Coordinator) *FinishBuild {
	return &FinishBuild{tx: tx, coord: coord}
}

type FinishInput struct {
	BuildID  uuid.UUID
	WorkerID string
	Success  bool
	Reason   string
}

func (f *FinishBuild) Execute(ctx context.Context, in FinishInput) error {
	return f.tx.Transact(ctx, func(a Adapters) error {
		if err := lockGraph(ctx, a); err != nil {
			return err
		}
		finished, err := a.Builds.UpdateByID(ctx, in.BuildID, func(b *build.Build) error {
			return b.Finish(in.WorkerID, in.Success, in.Reason, time.Now().UTC())
		})
		if err != nil {
			return err
		}
		return f.coord.Handle(ctx, a, finished.Events())
	})
}
