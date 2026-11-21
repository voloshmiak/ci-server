package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/project"
)

type SetDependencies struct {
	tx TransactionProvider
}

func NewSetDependencies(tx TransactionProvider) *SetDependencies {
	return &SetDependencies{tx: tx}
}

type DependencyChange struct {
	ProjectID uuid.UUID
	DependsOn []uuid.UUID
}

func (s *SetDependencies) Execute(ctx context.Context, change DependencyChange) (ProjectView, error) {
	var updated *project.Project
	err := s.tx.Transact(ctx, func(a Adapters) error {
		graph, err := a.Projects.Graph(ctx)
		if err != nil {
			return err
		}
		if err = graph.SetDependencies(change.ProjectID, change.DependsOn); err != nil {
			return err
		}
		updated, _ = graph.Project(change.ProjectID)
		return a.Projects.SaveDependencies(ctx, updated)
	})
	if err != nil {
		return ProjectView{}, err
	}
	return toProjectView(updated, "", projectStanding{}), nil
}
