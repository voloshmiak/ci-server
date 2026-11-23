package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type AppendLog struct {
	tx TransactionProvider
}

func NewAppendLog(tx TransactionProvider) *AppendLog {
	return &AppendLog{tx: tx}
}

type LogInput struct {
	BuildID  uuid.UUID
	WorkerID string
	Seq      int
	Text     string
}

func (l *AppendLog) Execute(ctx context.Context, in LogInput) error {
	return l.tx.Transact(ctx, func(a Adapters) error {
		if err := requireLease(ctx, a, in.BuildID, in.WorkerID); err != nil {
			return err
		}
		return a.Logs.Append(ctx, in.BuildID, build.LogChunk{Seq: in.Seq, Text: in.Text})
	})
}
