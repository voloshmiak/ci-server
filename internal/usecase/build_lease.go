package usecase

import (
	"context"
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/pipeline"
)

type LeaseBuild struct {
	tx    TransactionProvider
	coord *Coordinator
}

func NewLeaseBuild(tx TransactionProvider, coord *Coordinator) *LeaseBuild {
	return &LeaseBuild{tx: tx, coord: coord}
}

func (l *LeaseBuild) Execute(ctx context.Context, workerID string, now time.Time) (*Assignment, error) {
	var leased *build.Build
	err := l.tx.Transact(ctx, func(a Adapters) error {
		next, err := a.Builds.NextLeasable(ctx)
		if err != nil || next == nil {
			return err
		}
		leased, err = a.Builds.UpdateByID(ctx, next.ID(), func(b *build.Build) error {
			return b.Start(workerID, now)
		})
		if err != nil {
			return err
		}
		return l.coord.Handle(ctx, a, leased.Events())
	})
	if err != nil || leased == nil {
		return nil, err
	}
	return toAssignment(leased), nil
}

func toAssignment(b *build.Build) *Assignment {
	deps := make([]pipeline.Source, 0, len(b.Deps()))
	for _, dep := range b.Deps() {
		deps = append(deps, pipeline.Source{Name: dep.Name, RepoURL: dep.RepoURL, Commit: dep.Commit})
	}
	return &Assignment{
		BuildID: b.ID(),
		Project: pipeline.Source{Name: b.ProjectName(), RepoURL: b.RepoURL(), Branch: b.Branch(), Commit: b.Commit()},
		Deps:    deps,
	}
}
