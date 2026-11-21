package usecase_test

import (
	"context"
	"maps"
	"testing"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type fakeProjects struct {
	byID map[uuid.UUID]*project.Project
}

func copyProject(p *project.Project) *project.Project {
	return project.Restore(p.Snapshot())
}

func (f *fakeProjects) clones() []*project.Project {
	out := make([]*project.Project, 0, len(f.byID))
	for _, p := range f.byID {
		out = append(out, copyProject(p))
	}
	return out
}

func (f *fakeProjects) Graph(context.Context) (*project.Graph, error) {
	return project.NewGraph(f.clones()), nil
}

func (f *fakeProjects) ByID(_ context.Context, id uuid.UUID) (*project.Project, error) {
	p, ok := f.byID[id]
	if !ok {
		return nil, project.ErrNotFound
	}
	return copyProject(p), nil
}

func (f *fakeProjects) Add(_ context.Context, p *project.Project) error {
	for _, existing := range f.byID {
		if existing.Name() == p.Name() {
			return project.ErrNameTaken
		}
	}
	f.put(p)
	return nil
}

func (f *fakeProjects) put(p *project.Project) {
	if f.byID == nil {
		f.byID = make(map[uuid.UUID]*project.Project)
	}
	f.byID[p.ID()] = copyProject(p)
}

func (f *fakeProjects) SaveDependencies(_ context.Context, p *project.Project) error {
	if _, ok := f.byID[p.ID()]; !ok {
		return project.ErrNotFound
	}
	f.put(p)
	return nil
}

func (f *fakeProjects) UpdateByID(ctx context.Context, id uuid.UUID, update project.Update) (*project.Project, error) {
	p, err := f.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err = update(p); err != nil {
		return nil, err
	}
	f.put(p)
	return p, nil
}

func (f *fakeProjects) Remove(_ context.Context, id uuid.UUID) error {
	if _, ok := f.byID[id]; !ok {
		return project.ErrNotFound
	}
	delete(f.byID, id)
	return nil
}

func (f *fakeProjects) All(context.Context) ([]*project.Project, error) {
	return f.clones(), nil
}

type fakeProducts struct {
	byID map[uuid.UUID]*project.Product
}

func (f *fakeProducts) Add(_ context.Context, p *project.Product) error {
	for _, existing := range f.byID {
		if existing.Name() == p.Name() {
			return project.ErrNameTaken
		}
	}
	if f.byID == nil {
		f.byID = make(map[uuid.UUID]*project.Product)
	}
	f.byID[p.ID()] = p
	return nil
}

func (f *fakeProducts) ByID(_ context.Context, id uuid.UUID) (*project.Product, error) {
	p, ok := f.byID[id]
	if !ok {
		return nil, project.ErrNotFound
	}
	return p, nil
}

func (f *fakeProducts) ByName(_ context.Context, name project.Name) (*project.Product, error) {
	for _, p := range f.byID {
		if p.Name() == name {
			return p, nil
		}
	}
	return nil, project.ErrNotFound
}

type fakeBuilds struct {
	active map[uuid.UUID]bool
}

func (f *fakeBuilds) HasActive(_ context.Context, id uuid.UUID) (bool, error) {
	return f.active[id], nil
}

func (f *fakeBuilds) AddRun(context.Context, build.Run, []*build.Build) error { return nil }

func (f *fakeBuilds) NextLeasable(context.Context) (*build.Build, error) { return nil, nil }

func (f *fakeBuilds) UpdateByID(context.Context, uuid.UUID, build.Update) (*build.Build, error) {
	return nil, build.ErrNotFound
}

func (f *fakeBuilds) QueuedInRun(context.Context, uuid.UUID) ([]*build.Build, error) {
	return nil, nil
}

func (f *fakeBuilds) Running(context.Context) ([]*build.Build, error) { return nil, nil }

func (f *fakeBuilds) LastSuccessCommits(context.Context) (map[uuid.UUID]string, error) {
	return nil, nil
}

func (f *fakeBuilds) SaveStep(context.Context, uuid.UUID, build.Step) error { return nil }

type fakeLogs struct{}

func (fakeLogs) Append(context.Context, uuid.UUID, build.LogChunk) error { return nil }

type fakeEvents struct{}

func (fakeEvents) Publish(context.Context, ...build.Event) error { return nil }

type fakeTx struct {
	projects *fakeProjects
	products *fakeProducts
	builds   *fakeBuilds
	calls    int
}

func newFakeTx() *fakeTx {
	return &fakeTx{
		projects: &fakeProjects{},
		products: &fakeProducts{},
		builds:   &fakeBuilds{},
	}
}

func (f *fakeTx) Transact(ctx context.Context, fn func(usecase.Adapters) error) error {
	f.calls++
	if err := ctx.Err(); err != nil {
		return err
	}
	projects := make(map[uuid.UUID]*project.Project, len(f.projects.byID))
	for id, p := range f.projects.byID {
		projects[id] = copyProject(p)
	}
	products := maps.Clone(f.products.byID)
	err := fn(usecase.Adapters{
		Projects: f.projects,
		Products: f.products,
		Builds:   f.builds,
		Logs:     fakeLogs{},
		Events:   fakeEvents{},
	})
	if err != nil {
		f.projects.byID = projects
		f.products.byID = products
	}
	return err
}

func (f *fakeTx) addProject(t *testing.T, name string, productID *uuid.UUID, deps ...*project.Project) *project.Project {
	t.Helper()
	n, err := project.NewName(name)
	if err != nil {
		t.Fatalf("NewName(%q) error: %v", name, err)
	}
	r, err := project.NewRepoURL("https://example.com/" + name + ".git")
	if err != nil {
		t.Fatalf("NewRepoURL() error: %v", err)
	}
	p := project.New(n, r, project.RestoreBranch("main"), productID)
	f.projects.put(p)
	if len(deps) > 0 {
		graph, _ := f.projects.Graph(t.Context())
		ids := make([]uuid.UUID, len(deps))
		for i, d := range deps {
			ids[i] = d.ID()
		}
		if err := graph.SetDependencies(p.ID(), ids); err != nil {
			t.Fatalf("SetDependencies() error: %v", err)
		}
		updated, _ := graph.Project(p.ID())
		f.projects.put(updated)
		return updated
	}
	return p
}
