package usecase

import (
	"context"
	"uuid"
)

type buildDetails interface {
	buildReader
	causeReader
}

type FetchBuild struct {
	reader buildDetails
}

func NewFetchBuild(reader buildDetails) *FetchBuild {
	return &FetchBuild{reader: reader}
}

func (f *FetchBuild) Execute(ctx context.Context, id uuid.UUID) (BuildView, error) {
	b, err := f.reader.ByID(ctx, id)
	if err != nil {
		return BuildView{}, err
	}
	steps, err := f.reader.Steps(ctx, id)
	if err != nil {
		return BuildView{}, err
	}
	causes, err := f.reader.RunCauses(ctx, []uuid.UUID{b.RunID()})
	if err != nil {
		return BuildView{}, err
	}
	return toBuildView(b, steps, causes[b.RunID()]), nil
}
