package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

type TransactionProvider interface {
	Transact(context.Context, func(Adapters) error) error
}

type Adapters struct {
	Projects ProjectRepository
	Products ProductRepository
	Builds   BuildRepository
	Logs     LogRepository
	Events   EventPublisher
}

type ProjectRepository interface {
	Graph(context.Context) (*project.Graph, error)
	ByID(context.Context, uuid.UUID) (*project.Project, error)
	Add(context.Context, *project.Project) error
	SaveDependencies(context.Context, *project.Project) error
	UpdateByID(context.Context, uuid.UUID, project.Update) (*project.Project, error)
	Remove(context.Context, uuid.UUID) error
	All(context.Context) ([]*project.Project, error)
}

type ProductRepository interface {
	Add(context.Context, *project.Product) error
	ByID(context.Context, uuid.UUID) (*project.Product, error)
	ByName(context.Context, project.Name) (*project.Product, error)
}

type BuildRepository interface {
	AddRun(context.Context, build.Run, []*build.Build) error
	NextLeasable(context.Context) (*build.Build, error)
	UpdateByID(context.Context, uuid.UUID, build.Update) (*build.Build, error)
	QueuedInRun(ctx context.Context, runID uuid.UUID) ([]*build.Build, error)
	Running(context.Context) ([]*build.Build, error)
	HasActive(ctx context.Context, projectID uuid.UUID) (bool, error)
	LastSuccessCommits(context.Context) (map[uuid.UUID]string, error)
	SaveStep(ctx context.Context, buildID uuid.UUID, s build.Step) error
}

type LogRepository interface {
	Append(ctx context.Context, buildID uuid.UUID, c build.LogChunk) error
}

type EventPublisher interface {
	Publish(context.Context, ...build.Event) error
}
