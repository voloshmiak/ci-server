package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type ReadLog struct {
	reader buildReader
}

func NewReadLog(reader buildReader) *ReadLog {
	return &ReadLog{reader: reader}
}

type LogQuery struct {
	BuildID  uuid.UUID
	AfterSeq int
}

func (r *ReadLog) Execute(ctx context.Context, q LogQuery) ([]build.LogChunk, error) {
	if _, err := r.reader.ByID(ctx, q.BuildID); err != nil {
		return nil, err
	}
	return r.reader.Logs(ctx, q.BuildID, q.AfterSeq)
}
