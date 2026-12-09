package usecase_test

import (
	"context"
	"maps"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type fakeProjects struct {
	byID       map[uuid.UUID]*project.Project
	graphCalls int
}

func copyProject(p *project.Project) *project.Project {
	return project.Restore(p.Snapshot())
}

func (f *fakeProjects) Graph(context.Context) (*project.Graph, error) {
	f.graphCalls++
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

func (f *fakeProjects) put(p *project.Project) {
	if f.byID == nil {
		f.byID = make(map[uuid.UUID]*project.Project)
	}
	f.byID[p.ID()] = copyProject(p)
}

func (f *fakeProjects) clones() []*project.Project {
	out := make([]*project.Project, 0, len(f.byID))
	for _, p := range f.byID {
		out = append(out, copyProject(p))
	}
	return out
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
	active   map[uuid.UUID]bool
	runs     []build.Run
	order    []uuid.UUID
	byID     map[uuid.UUID]build.Snapshot
	steps    map[uuid.UUID][]build.Step
	onUpdate func()
}

func (f *fakeBuilds) HasActive(_ context.Context, id uuid.UUID) (bool, error) {
	if f.active[id] {
		return true, nil
	}
	for _, b := range f.all() {
		if b.ProjectID() == id && (b.Status() == build.StatusQueued || b.Status() == build.StatusRunning) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeBuilds) AddRun(_ context.Context, run build.Run, builds []*build.Build) error {
	f.runs = append(f.runs, run)
	for _, b := range builds {
		f.store(b)
	}
	return nil
}

func (f *fakeBuilds) NextLeasable(context.Context) (*build.Build, error) {
	all := f.all()
	for _, candidate := range all {
		if candidate.Status() != build.StatusQueued {
			continue
		}
		if f.leasable(candidate, all) {
			return candidate, nil
		}
	}
	return nil, nil
}

func (f *fakeBuilds) UpdateByID(_ context.Context, id uuid.UUID, update build.Update) (*build.Build, error) {
	if f.onUpdate != nil {
		f.onUpdate()
	}
	b, err := f.load(id)
	if err != nil {
		return nil, err
	}
	if err = update(b); err != nil {
		return nil, err
	}
	f.store(b)
	return b, nil
}

func (f *fakeBuilds) QueuedInRun(_ context.Context, runID uuid.UUID) ([]*build.Build, error) {
	var out []*build.Build
	for _, b := range f.all() {
		if b.RunID() == runID && b.Status() == build.StatusQueued {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeBuilds) Running(context.Context) ([]*build.Build, error) {
	var out []*build.Build
	for _, b := range f.all() {
		if b.Status() == build.StatusRunning {
			out = append(out, b)
		}
	}
	return out, nil
}

func (f *fakeBuilds) LastSuccessCommits(context.Context) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string)
	for _, b := range f.all() {
		if b.Status() == build.StatusSuccess {
			out[b.ProjectID()] = b.Commit()
		}
	}
	return out, nil
}

func (f *fakeBuilds) SaveStep(_ context.Context, id uuid.UUID, s build.Step) error {
	if f.steps == nil {
		f.steps = make(map[uuid.UUID][]build.Step)
	}
	f.steps[id] = append(f.steps[id], s)
	return nil
}

func (f *fakeBuilds) store(b *build.Build) {
	if f.byID == nil {
		f.byID = make(map[uuid.UUID]build.Snapshot)
	}
	if _, ok := f.byID[b.ID()]; !ok {
		f.order = append(f.order, b.ID())
	}
	f.byID[b.ID()] = b.Snapshot()
}

func (f *fakeBuilds) load(id uuid.UUID) (*build.Build, error) {
	s, ok := f.byID[id]
	if !ok {
		return nil, build.ErrNotFound
	}
	return build.Restore(s)
}

func (f *fakeBuilds) all() []*build.Build {
	out := make([]*build.Build, 0, len(f.order))
	for _, id := range f.order {
		b, _ := f.load(id)
		out = append(out, b)
	}
	return out
}

func (f *fakeBuilds) forProject(projectID uuid.UUID) *build.Build {
	for _, b := range f.all() {
		if b.ProjectID() == projectID {
			return b
		}
	}
	return nil
}

func (f *fakeBuilds) leasable(candidate *build.Build, all []*build.Build) bool {
	for _, other := range all {
		if other.ProjectID() == candidate.ProjectID() && other.Status() == build.StatusRunning {
			return false
		}
	}
	for _, dep := range candidate.Deps() {
		for _, other := range all {
			sameRunDep := other.RunID() == candidate.RunID() && other.ProjectID() == dep.ProjectID
			if sameRunDep && other.Status() != build.StatusSuccess {
				return false
			}
		}
	}
	return true
}

type fakeLogs struct {
	chunks map[uuid.UUID][]build.LogChunk
}

func (f *fakeLogs) Append(_ context.Context, id uuid.UUID, c build.LogChunk) error {
	if f.chunks == nil {
		f.chunks = make(map[uuid.UUID][]build.LogChunk)
	}
	f.chunks[id] = append(f.chunks[id], c)
	return nil
}

type fakeEvents struct {
	published []build.Event
}

func (f *fakeEvents) Publish(_ context.Context, events ...build.Event) error {
	f.published = append(f.published, events...)
	return nil
}

type fakeHeads struct {
	commits  map[string]string
	errs     map[string]error
	calls    []string
	sequence bool
}

func (f *fakeHeads) Head(_ context.Context, repoURL, _ string) (string, error) {
	f.calls = append(f.calls, repoURL)
	if err := f.errs[repoURL]; err != nil {
		return "", err
	}
	if f.sequence {
		return repoURL + "@" + strconv.Itoa(len(f.calls)), nil
	}
	return f.commits[repoURL], nil
}

type fakeTx struct {
	projects *fakeProjects
	products *fakeProducts
	builds   *fakeBuilds
	logs     *fakeLogs
	events   *fakeEvents
	calls    int
	inside   bool
}

func newFakeTx() *fakeTx {
	return &fakeTx{
		projects: &fakeProjects{},
		products: &fakeProducts{},
		builds:   &fakeBuilds{},
		logs:     &fakeLogs{},
		events:   &fakeEvents{},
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
	f.inside = true
	err := fn(f.adapters())
	f.inside = false
	if err != nil {
		f.projects.byID = projects
		f.products.byID = products
	}
	return err
}

func (f *fakeTx) adapters() usecase.Adapters {
	return usecase.Adapters{
		Projects: f.projects,
		Products: f.products,
		Builds:   f.builds,
		Logs:     f.logs,
		Events:   f.events,
	}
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

type diamond struct {
	tx    *fakeTx
	heads *fakeHeads
	core  *project.Project
	api   *project.Project
	web   *project.Project
	app   *project.Project
}

func newDiamond(t *testing.T) diamond {
	t.Helper()
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	api := tx.addProject(t, "api", nil, core)
	web := tx.addProject(t, "web", nil, core)
	app := tx.addProject(t, "app", nil, api, web)
	heads := &fakeHeads{commits: map[string]string{}}
	for _, p := range []*project.Project{core, api, web, app} {
		heads.commits[p.RepoURL().String()] = "head-" + p.Name().String()
	}
	return diamond{tx: tx, heads: heads, core: core, api: api, web: web, app: app}
}

func (d diamond) trigger(t *testing.T, initiator *project.Project) uuid.UUID {
	t.Helper()
	runID, err := usecase.NewTriggerRun(d.tx, d.tx.projects, d.heads, usecase.NewCoordinator()).Execute(
		t.Context(), usecase.RunRequest{ProjectID: initiator.ID(), Cause: build.CauseManual})
	if err != nil {
		t.Fatalf("TriggerRun.Execute() error: %v", err)
	}
	return runID
}

func (d diamond) lease(t *testing.T, workerID string, now time.Time) *usecase.Assignment {
	t.Helper()
	got, err := usecase.NewLeaseBuild(d.tx, usecase.NewCoordinator()).Execute(t.Context(), workerID, now)
	if err != nil {
		t.Fatalf("LeaseBuild.Execute() error: %v", err)
	}
	return got
}

func (d diamond) finish(t *testing.T, a *usecase.Assignment, workerID string, success bool) {
	t.Helper()
	err := usecase.NewFinishBuild(d.tx, usecase.NewCoordinator()).Execute(t.Context(), usecase.FinishInput{
		BuildID:  a.BuildID,
		WorkerID: workerID,
		Success:  success,
		Reason:   "done",
	})
	if err != nil {
		t.Fatalf("FinishBuild.Execute() error: %v", err)
	}
}
