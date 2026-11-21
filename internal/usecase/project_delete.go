package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/project"
)

type DeleteProject struct {
	tx TransactionProvider
}

func NewDeleteProject(tx TransactionProvider) *DeleteProject {
	return &DeleteProject{tx: tx}
}

func (d *DeleteProject) Execute(ctx context.Context, id uuid.UUID) error {
	return d.tx.Transact(ctx, func(a Adapters) error {
		graph, err := a.Projects.Graph(ctx)
		if err != nil {
			return err
		}
		if _, ok := graph.Project(id); !ok {
			return project.ErrNotFound
		}
		if len(graph.Dependents(id)) > 0 {
			return project.ErrHasDependents
		}
		active, err := a.Builds.HasActive(ctx, id)
		if err != nil {
			return err
		}
		if active {
			return project.ErrBuildActive
		}
		return a.Projects.Remove(ctx, id)
	})
}
