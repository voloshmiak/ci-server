package project_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/project"
)

type diamond struct {
	graph               *project.Graph
	core, api, web, app *project.Project
}

func namedProject(name string) *project.Project {
	return project.New(
		project.RestoreName(name),
		project.RestoreRepoURL("https://github.com/a/"+name+".git"),
		project.RestoreBranch("main"),
		nil,
	)
}

func newDiamond(t *testing.T) diamond {
	t.Helper()
	d := diamond{
		core: namedProject("core"),
		api:  namedProject("api"),
		web:  namedProject("web"),
		app:  namedProject("app"),
	}
	d.graph = project.NewGraph([]*project.Project{d.app, d.web, d.api, d.core})
	steps := []struct {
		p    *project.Project
		deps []uuid.UUID
	}{
		{d.api, []uuid.UUID{d.core.ID()}},
		{d.web, []uuid.UUID{d.core.ID()}},
		{d.app, []uuid.UUID{d.api.ID(), d.web.ID()}},
	}
	for _, s := range steps {
		if err := d.graph.SetDependencies(s.p.ID(), s.deps); err != nil {
			t.Fatal(err)
		}
	}
	return d
}

func ids(ps ...*project.Project) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.ID())
	}
	return out
}

func TestSetDependenciesRejectsCycle(t *testing.T) {
	d := newDiamond(t)
	before := d.graph.Order()

	err := d.graph.SetDependencies(d.core.ID(), ids(d.app))

	if !errors.Is(err, project.ErrCycle) {
		t.Fatalf("err = %v, want ErrCycle", err)
	}
	cycle, ok := errors.AsType[*project.CycleError](err)
	if !ok {
		t.Fatalf("err = %T, want *CycleError", err)
	}
	var got []string
	for _, n := range cycle.Names {
		got = append(got, n.String())
	}
	if diff := cmp.Diff([]string{"core", "app", "api", "core"}, got); diff != "" {
		t.Errorf("names mismatch (-want +got):\n%s", diff)
	}
	if want := "dependency cycle: core -> app -> api -> core"; err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
	if diff := cmp.Diff(before, d.graph.Order()); diff != "" {
		t.Errorf("order changed (-before +after):\n%s", diff)
	}
	if len(d.core.DependsOn()) != 0 {
		t.Errorf("core dependsOn = %v, want empty", d.core.DependsOn())
	}
}

func TestSetDependenciesRejectsSelfDependency(t *testing.T) {
	d := newDiamond(t)

	err := d.graph.SetDependencies(d.api.ID(), ids(d.api))

	if !errors.Is(err, project.ErrCycle) {
		t.Fatalf("err = %v, want ErrCycle", err)
	}
	if want := "dependency cycle: api -> api"; err.Error() != want {
		t.Errorf("Error() = %q, want %q", err.Error(), want)
	}
}

func TestSetDependenciesUnknown(t *testing.T) {
	d := newDiamond(t)

	if err := d.graph.SetDependencies(uuid.NewV7(), nil); !errors.Is(err, project.ErrNotFound) {
		t.Errorf("unknown id: err = %v, want ErrNotFound", err)
	}
	if err := d.graph.SetDependencies(d.core.ID(), []uuid.UUID{uuid.NewV7()}); !errors.Is(err, project.ErrUnknownDependency) {
		t.Errorf("unknown dependency: err = %v, want ErrUnknownDependency", err)
	}
}

func TestSetDependenciesUpdatesProjectDeduplicatedAndSorted(t *testing.T) {
	d := newDiamond(t)

	if err := d.graph.SetDependencies(d.app.ID(), []uuid.UUID{d.web.ID(), d.api.ID(), d.web.ID()}); err != nil {
		t.Fatal(err)
	}

	if diff := cmp.Diff(ids(d.api, d.web), d.app.DependsOn()); diff != "" {
		t.Errorf("DependsOn mismatch (-want +got):\n%s", diff)
	}
}

func TestOrderDiamond(t *testing.T) {
	d := newDiamond(t)

	if diff := cmp.Diff(ids(d.core, d.api, d.web, d.app), d.graph.Order()); diff != "" {
		t.Errorf("order mismatch (-want +got):\n%s", diff)
	}
}

func TestDownstreamUpstream(t *testing.T) {
	d := newDiamond(t)

	if diff := cmp.Diff(ids(d.api, d.web, d.app), d.graph.Downstream(d.core.ID())); diff != "" {
		t.Errorf("downstream(core) mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(ids(d.core, d.api, d.web), d.graph.Upstream(d.app.ID())); diff != "" {
		t.Errorf("upstream(app) mismatch (-want +got):\n%s", diff)
	}
	if got := d.graph.Downstream(d.app.ID()); len(got) != 0 {
		t.Errorf("downstream(app) = %v, want empty", got)
	}
}

func TestDependents(t *testing.T) {
	d := newDiamond(t)

	if diff := cmp.Diff(ids(d.api, d.web), d.graph.Dependents(d.core.ID())); diff != "" {
		t.Errorf("dependents(core) mismatch (-want +got):\n%s", diff)
	}
	if got := d.graph.Dependents(d.app.ID()); len(got) != 0 {
		t.Errorf("dependents(app) = %v, want empty", got)
	}
}

func headsFor(d diamond) map[uuid.UUID]string {
	return map[uuid.UUID]string{
		d.core.ID(): "c1",
		d.api.ID():  "a1",
		d.web.ID():  "w1",
		d.app.ID():  "p1",
	}
}

func TestPlanIncludesInitiatorAndDownstream(t *testing.T) {
	d := newDiamond(t)
	heads := headsFor(d)

	got := d.graph.Plan(d.api.ID(), heads, heads)

	if diff := cmp.Diff(ids(d.api, d.app), got); diff != "" {
		t.Errorf("plan mismatch (-want +got):\n%s", diff)
	}
}

func TestPlanAddsStaleUpstream(t *testing.T) {
	d := newDiamond(t)
	heads := headsFor(d)
	lastSuccess := headsFor(d)
	lastSuccess[d.core.ID()] = "old"

	got := d.graph.Plan(d.app.ID(), heads, lastSuccess)
	if diff := cmp.Diff(ids(d.core, d.app), got); diff != "" {
		t.Errorf("plan mismatch (-want +got):\n%s", diff)
	}

	got = d.graph.Plan(d.app.ID(), heads, nil)
	if diff := cmp.Diff(ids(d.core, d.api, d.web, d.app), got); diff != "" {
		t.Errorf("plan without lastSuccess mismatch (-want +got):\n%s", diff)
	}
}

func TestGraphProjectLookup(t *testing.T) {
	d := newDiamond(t)
	got, ok := d.graph.Project(d.api.ID())
	if !ok || got != d.api {
		t.Fatalf("Project(api) = %v, %v", got, ok)
	}
	if _, ok := d.graph.Project(uuid.NewV7()); ok {
		t.Fatal("Project(unknown) found")
	}
}
