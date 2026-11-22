package usecase_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
)

type fakeReader struct {
	projects   []*project.Project
	products   []*project.Product
	statuses   map[uuid.UUID]build.Status
	statsTree  []*stats.Product
	standalone []*stats.Project
	builds     []*build.Build
	steps      map[uuid.UUID][]build.Step
	logs       map[uuid.UUID][]build.LogChunk
	limits     []int
	causes     map[uuid.UUID]string
}

func (f *fakeReader) All(context.Context) ([]*project.Project, error) { return f.projects, nil }

func (f *fakeReader) AllProducts(context.Context) ([]*project.Product, error) {
	return f.products, nil
}

func (f *fakeReader) LatestByProject(context.Context) (map[uuid.UUID]build.Status, error) {
	return f.statuses, nil
}

func (f *fakeReader) Tree(context.Context) ([]*stats.Product, []*stats.Project, error) {
	return f.statsTree, f.standalone, nil
}

func (f *fakeReader) ByID(_ context.Context, id uuid.UUID) (*build.Build, error) {
	for _, b := range f.builds {
		if b.ID() == id {
			return b, nil
		}
	}
	return nil, build.ErrNotFound
}

func (f *fakeReader) ByProject(_ context.Context, id uuid.UUID, limit int) ([]*build.Build, error) {
	f.limits = append(f.limits, limit)
	var out []*build.Build
	for _, b := range f.builds {
		if b.ProjectID() == id {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeReader) RunCauses(_ context.Context, runIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(runIDs))
	for _, id := range runIDs {
		if cause, ok := f.causes[id]; ok {
			out[id] = cause
		}
	}
	return out, nil
}

func (f *fakeReader) Steps(_ context.Context, id uuid.UUID) ([]build.Step, error) {
	return f.steps[id], nil
}

func (f *fakeReader) Logs(_ context.Context, id uuid.UUID, after int) ([]build.LogChunk, error) {
	var out []build.LogChunk
	for _, c := range f.logs[id] {
		if c.Seq > after {
			out = append(out, c)
		}
	}
	return out, nil
}

func statsBuilds(spec string) []*stats.Build {
	var out []*stats.Build
	for _, c := range spec {
		status := build.StatusFailed
		if c == 'S' {
			status = build.StatusSuccess
		}
		out = append(out, &stats.Build{Status: status, Duration: 10 * time.Second})
	}
	return out
}

func newBuild(t *testing.T, p *project.Project) *build.Build {
	t.Helper()
	return build.New(uuid.NewV7(), p.ID(), p.Name().String(), p.RepoURL().String(), "main", "abc123", nil)
}
