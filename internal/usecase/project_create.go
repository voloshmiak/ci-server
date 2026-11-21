package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/project"
)

type CreateProject struct {
	tx TransactionProvider
}

func NewCreateProject(tx TransactionProvider) *CreateProject {
	return &CreateProject{tx: tx}
}

type NewProject struct {
	Name      string
	RepoURL   string
	Branch    string
	ProductID *uuid.UUID
}

func (c *CreateProject) Execute(ctx context.Context, in NewProject) (ProjectView, error) {
	name, err := project.NewName(in.Name)
	if err != nil {
		return ProjectView{}, &FieldError{Field: FieldName, Err: err}
	}
	repo, err := project.NewRepoURL(in.RepoURL)
	if err != nil {
		return ProjectView{}, &FieldError{Field: FieldRepoURL, Err: err}
	}
	branch, err := project.NewBranch(in.Branch)
	if err != nil {
		return ProjectView{}, &FieldError{Field: FieldBranch, Err: err}
	}
	created := project.New(name, repo, branch, in.ProductID)
	err = c.tx.Transact(ctx, func(a Adapters) error {
		if in.ProductID != nil {
			if _, err := a.Products.ByID(ctx, *in.ProductID); err != nil {
				return err
			}
		}
		return a.Projects.Add(ctx, created)
	})
	if err != nil {
		return ProjectView{}, err
	}
	return toProjectView(created, "", projectStanding{}), nil
}
