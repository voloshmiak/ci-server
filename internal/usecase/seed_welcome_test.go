package usecase_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type fakeLocalRepos struct {
	dirs []string
	seen map[string][]string
}

func (f *fakeLocalRepos) Init(_ context.Context, dir string) error {
	f.dirs = append(f.dirs, dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if f.seen == nil {
		f.seen = make(map[string][]string)
	}
	for _, e := range entries {
		f.seen[filepath.Base(dir)] = append(f.seen[filepath.Base(dir)], e.Name())
	}
	return nil
}

type recordingTrigger struct {
	requests []usecase.RunRequest
	err      error
}

func (r *recordingTrigger) Execute(_ context.Context, req usecase.RunRequest) (uuid.UUID, error) {
	if r.err != nil {
		return uuid.UUID{}, r.err
	}
	r.requests = append(r.requests, req)
	return uuid.UUID{}, nil
}

func (r *recordingTrigger) ByProject(_ context.Context, id uuid.UUID, _ int) ([]*build.Build, error) {
	for _, req := range r.requests {
		if req.ProjectID == id {
			return []*build.Build{{}}, nil
		}
	}
	return nil, nil
}

type flakyDependencies struct {
	inner *usecase.SetDependencies
	err   error
	calls int
}

func (f *flakyDependencies) Execute(ctx context.Context, change usecase.DependencyChange) (usecase.ProjectView, error) {
	f.calls++
	if f.err != nil {
		return usecase.ProjectView{}, f.err
	}
	return f.inner.Execute(ctx, change)
}

func welcomeSource() fstest.MapFS {
	src := fstest.MapFS{}
	for _, name := range []string{"core", "api", "web", "app", "broken-demo"} {
		src[name+"/go.mod.txt"] = &fstest.MapFile{Data: []byte("module example/" + name + "\n")}
		src[name+"/main.go"] = &fstest.MapFile{Data: []byte("package " + name + "\n")}
	}
	return src
}

type seedFixture struct {
	tx      *fakeTx
	git     *fakeLocalRepos
	trigger *recordingTrigger
	deps    *flakyDependencies
	seed    *usecase.SeedWelcome
	repoDir string
}

func newSeedFixture(t *testing.T) seedFixture {
	t.Helper()
	tx := newFakeTx()
	git := &fakeLocalRepos{}
	trigger := &recordingTrigger{}
	deps := &flakyDependencies{inner: usecase.NewSetDependencies(tx)}
	return seedFixture{
		tx:      tx,
		git:     git,
		trigger: trigger,
		deps:    deps,
		seed:    usecase.NewSeedWelcome(tx, deps, trigger, trigger, git),
		repoDir: t.TempDir(),
	}
}

func (f seedFixture) execute(t *testing.T) error {
	t.Helper()
	return f.seed.Execute(t.Context(), usecase.SeedInput{Source: welcomeSource(), RepoDir: f.repoDir})
}

func (f seedFixture) run(t *testing.T) {
	t.Helper()
	if err := f.execute(t); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
}

func (f seedFixture) assertSeeded(t *testing.T) {
	t.Helper()
	byName := map[string]*project.Project{}
	for _, p := range f.tx.projects.byID {
		byName[p.Name().String()] = p
	}
	if got := len(byName["app"].DependsOn()); got != 3 {
		t.Errorf("app has %d dependencies, want 3", got)
	}
	if got := len(f.git.dirs); got != 5 {
		t.Errorf("Init called %d times, want 5", got)
	}
	want := []usecase.RunRequest{
		{ProjectID: byName["core"].ID(), Cause: build.CauseWelcome},
		{ProjectID: byName["broken-demo"].ID(), Cause: build.CauseWelcome},
	}
	if diff := cmp.Diff(want, f.trigger.requests); diff != "" {
		t.Errorf("runs mismatch (-want +got):\n%s", diff)
	}
}

func TestSeedCreatesProductAndRuns(t *testing.T) {
	f := newSeedFixture(t)
	f.run(t)

	name, _ := project.NewName("welcome")
	product, err := f.tx.products.ByName(t.Context(), name)
	if err != nil {
		t.Fatalf("ByName(welcome) error: %v", err)
	}
	byName := map[string]*project.Project{}
	for _, p := range f.tx.projects.byID {
		byName[p.Name().String()] = p
	}
	if len(byName) != 5 {
		t.Fatalf("created %d projects, want 5", len(byName))
	}
	for n, p := range byName {
		wantURL := project.NewLocalRepoURL(filepath.Join(f.repoDir, n)).String()
		if p.RepoURL().String() != wantURL {
			t.Errorf("%s RepoURL = %q, want %q", n, p.RepoURL(), wantURL)
		}
		if p.ProductID() == nil || *p.ProductID() != product.ID() {
			t.Errorf("%s ProductID = %v, want %v", n, p.ProductID(), product.ID())
		}
	}

	wantDeps := map[string][]string{
		"core":        nil,
		"api":         {"core"},
		"web":         {"core"},
		"app":         {"api", "core", "web"},
		"broken-demo": nil,
	}
	for n, want := range wantDeps {
		var got []string
		for _, id := range byName[n].DependsOn() {
			dep, _ := f.tx.projects.ByID(t.Context(), id)
			got = append(got, dep.Name().String())
		}
		slices.Sort(got)
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("%s dependencies mismatch (-want +got):\n%s", n, diff)
		}
	}

	want := []usecase.RunRequest{
		{ProjectID: byName["core"].ID(), Cause: build.CauseWelcome},
		{ProjectID: byName["broken-demo"].ID(), Cause: build.CauseWelcome},
	}
	if diff := cmp.Diff(want, f.trigger.requests); diff != "" {
		t.Errorf("runs mismatch (-want +got):\n%s", diff)
	}
}

func TestSeedInitializesRepositoriesWithRenamedGoMod(t *testing.T) {
	f := newSeedFixture(t)
	f.run(t)

	if len(f.git.dirs) != 5 {
		t.Fatalf("Init called %d times, want 5", len(f.git.dirs))
	}
	for _, n := range []string{"core", "api", "web", "app", "broken-demo"} {
		got := f.git.seen[n]
		slices.Sort(got)
		if diff := cmp.Diff([]string{"go.mod", "main.go"}, got); diff != "" {
			t.Errorf("%s files mismatch (-want +got):\n%s", n, diff)
		}
	}
}

func TestSeedIsIdempotent(t *testing.T) {
	f := newSeedFixture(t)
	f.run(t)
	projects := len(f.tx.projects.byID)
	inits := len(f.git.dirs)
	runs := len(f.trigger.requests)

	f.run(t)

	if got := len(f.tx.projects.byID); got != projects {
		t.Errorf("projects = %d after second seed, want %d", got, projects)
	}
	if got := len(f.git.dirs); got != inits {
		t.Errorf("Init called %d times after second seed, want %d", got, inits)
	}
	if got := len(f.trigger.requests); got != runs {
		t.Errorf("runs = %d after second seed, want %d", got, runs)
	}
}

func TestSeedKeepsDependenciesEditedByUser(t *testing.T) {
	f := newSeedFixture(t)
	f.run(t)
	var app *project.Project
	for _, p := range f.tx.projects.byID {
		if p.Name().String() == "app" {
			app = p
		}
	}
	edited := app.DependsOn()[:1]
	f.tx.projects.byID[app.ID()] = project.Restore(withDependencies(app, edited))
	callsBefore := f.deps.calls

	f.run(t)

	if f.deps.calls != callsBefore {
		t.Errorf("dependencies were linked %d more times on restart, want 0", f.deps.calls-callsBefore)
	}
	got, _ := f.tx.projects.ByID(t.Context(), app.ID())
	if diff := cmp.Diff(edited, got.DependsOn()); diff != "" {
		t.Errorf("app dependencies changed on restart (-want +got):\n%s", diff)
	}
}

func withDependencies(p *project.Project, deps []uuid.UUID) project.Snapshot {
	snapshot := p.Snapshot()
	snapshot.DependsOn = deps
	return snapshot
}

func TestSeedResumesAfterDependencyFailure(t *testing.T) {
	f := newSeedFixture(t)
	f.deps.err = errors.New("boom")
	if err := f.execute(t); err == nil {
		t.Fatal("Execute() returned nil error with failing dependencies")
	}
	if len(f.trigger.requests) != 0 {
		t.Fatalf("runs triggered before dependencies were set: %d", len(f.trigger.requests))
	}

	f.deps.err = nil
	f.run(t)

	f.assertSeeded(t)
}

func TestSeedResumesAfterTriggerFailure(t *testing.T) {
	f := newSeedFixture(t)
	f.trigger.err = errors.New("boom")
	if err := f.execute(t); err == nil {
		t.Fatal("Execute() returned nil error with failing trigger")
	}

	f.trigger.err = nil
	f.run(t)

	f.assertSeeded(t)
}

func TestSeedTriggersOnlyMissingRuns(t *testing.T) {
	f := newSeedFixture(t)
	f.run(t)
	f.trigger.requests = f.trigger.requests[:1]

	f.run(t)

	if got := len(f.trigger.requests); got != 2 {
		t.Errorf("runs = %d, want the missing run restored for a total of 2", got)
	}
}

func TestSeedFailsWhenProjectIsMissing(t *testing.T) {
	f := newSeedFixture(t)
	f.run(t)
	for id, p := range f.tx.projects.byID {
		if p.Name().String() == "web" {
			delete(f.tx.projects.byID, id)
		}
	}

	err := f.execute(t)

	if err == nil || !strings.Contains(err.Error(), "web") {
		t.Errorf("Execute() error = %v, want it to name the missing project web", err)
	}
}
