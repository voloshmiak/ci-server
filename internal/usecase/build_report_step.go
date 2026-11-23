package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type ReportStep struct {
	tx TransactionProvider
}

func NewReportStep(tx TransactionProvider) *ReportStep {
	return &ReportStep{tx: tx}
}

type StepInput struct {
	BuildID  uuid.UUID
	WorkerID string
	Step     build.Step
}

func (r *ReportStep) Execute(ctx context.Context, in StepInput) error {
	return r.tx.Transact(ctx, func(a Adapters) error {
		if err := requireLease(ctx, a, in.BuildID, in.WorkerID); err != nil {
			return err
		}
		return a.Builds.SaveStep(ctx, in.BuildID, in.Step)
	})
}
