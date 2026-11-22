package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

const recentBuildsLimit = 50

type projectGetter interface {
	ByID(context.Context, uuid.UUID) (*project.Project, error)
}

type buildReader interface {
	ByID(context.Context, uuid.UUID) (*build.Build, error)
	ByProject(ctx context.Context, projectID uuid.UUID, limit int) ([]*build.Build, error)
	Steps(ctx context.Context, buildID uuid.UUID) ([]build.Step, error)
	Logs(ctx context.Context, buildID uuid.UUID, afterSeq int) ([]build.LogChunk, error)
}

type causeReader interface {
	RunCauses(ctx context.Context, runIDs []uuid.UUID) (map[uuid.UUID]string, error)
}

type projectActivity interface {
	buildReader
	causeReader
	statusReader
	statsReader
}

type FetchProject struct {
	projects projectGetter
	activity projectActivity
}

func NewFetchProject(projects projectGetter, activity projectActivity) *FetchProject {
	return &FetchProject{projects: projects, activity: activity}
}

func (f *FetchProject) Execute(ctx context.Context, id uuid.UUID) (ProjectView, []BuildView, error) {
	p, err := f.projects.ByID(ctx, id)
	if err != nil {
		return ProjectView{}, nil, err
	}
	statuses, err := f.activity.LatestByProject(ctx)
	if err != nil {
		return ProjectView{}, nil, err
	}
	products, standalone, err := f.activity.Tree(ctx)
	if err != nil {
		return ProjectView{}, nil, err
	}
	builds, err := f.activity.ByProject(ctx, id, recentBuildsLimit)
	if err != nil {
		return ProjectView{}, nil, err
	}
	causes, err := f.activity.RunCauses(ctx, runIDsOf(builds))
	if err != nil {
		return ProjectView{}, nil, err
	}
	views := make([]BuildView, 0, len(builds))
	for _, b := range builds {
		steps, err := f.activity.Steps(ctx, b.ID())
		if err != nil {
			return ProjectView{}, nil, err
		}
		views = append(views, toBuildView(b, steps, causes[b.RunID()]))
	}
	return toProjectView(p, statuses[id], standings(products, standalone)[id]), views, nil
}

func runIDsOf(builds []*build.Build) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(builds))
	for _, b := range builds {
		ids = append(ids, b.RunID())
	}
	return ids
}
