package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

var snapshotOptions = []cmp.Option{
	cmp.AllowUnexported(project.Name{}, project.RepoURL{}, project.Branch{}),
	cmpopts.EquateApproxTime(time.Millisecond),
}

func newTestProject(t *testing.T, name string) *project.Project {
	t.Helper()
	n, err := project.NewName(name)
	if err != nil {
		t.Fatalf("NewName(%q) error: %v", name, err)
	}
	repo, err := project.NewRepoURL("https://example.com/" + name + ".git")
	if err != nil {
		t.Fatalf("NewRepoURL() error: %v", err)
	}
	branch, err := project.NewBranch("main")
	if err != nil {
		t.Fatalf("NewBranch() error: %v", err)
	}
	return project.New(n, repo, branch, nil)
}

func addProjects(t *testing.T, db *Database, names ...string) map[string]*project.Project {
	t.Helper()
	added := make(map[string]*project.Project, len(names))
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		for _, name := range names {
			p := newTestProject(t, name)
			if err := a.Projects.Add(t.Context(), p); err != nil {
				return err
			}
			added[name] = p
		}
		return nil
	})
	if err != nil {
		t.Fatalf("add projects: %v", err)
	}
	return added
}

func setDependencies(ctx context.Context, a usecase.Adapters, id uuid.UUID, deps ...uuid.UUID) error {
	graph, err := a.Projects.Graph(ctx)
	if err != nil {
		return err
	}
	if err = graph.SetDependencies(id, deps); err != nil {
		return err
	}
	p, _ := graph.Project(id)
	return a.Projects.SaveDependencies(ctx, p)
}

func TestProjectsRoundTrip(t *testing.T) {
	db := testDB(t)
	want := addProjects(t, db, "core")["core"]

	got, err := NewProjects(db).ByID(t.Context(), want.ID())
	if err != nil {
		t.Fatalf("ByID() error: %v", err)
	}

	if diff := cmp.Diff(want.Snapshot(), got.Snapshot(), snapshotOptions...); diff != "" {
		t.Errorf("snapshot mismatch (-want +got):\n%s", diff)
	}
}

func TestByIDNotFound(t *testing.T) {
	db := testDB(t)

	_, err := NewProjects(db).ByID(t.Context(), uuid.NewV7())

	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("ByID() error = %v, want %v", err, project.ErrNotFound)
	}
}

func TestAddDuplicateNameIsNameTaken(t *testing.T) {
	db := testDB(t)
	addProjects(t, db, "core")

	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		return a.Projects.Add(t.Context(), newTestProject(t, "core"))
	})

	if !errors.Is(err, project.ErrNameTaken) {
		t.Errorf("Add() error = %v, want %v", err, project.ErrNameTaken)
	}
}

func TestSaveDependenciesAndGraph(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api", "web", "app")
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		for name, deps := range map[string][]string{"api": {"core"}, "web": {"core"}, "app": {"api", "web"}} {
			ids := make([]uuid.UUID, 0, len(deps))
			for _, dep := range deps {
				ids = append(ids, p[dep].ID())
			}
			if err := setDependencies(t.Context(), a, p[name].ID(), ids...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("save dependencies: %v", err)
	}

	var graph *project.Graph
	err = NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		var err error
		graph, err = a.Projects.Graph(t.Context())
		return err
	})
	if err != nil {
		t.Fatalf("Graph() error: %v", err)
	}

	want := []uuid.UUID{p["core"].ID(), p["api"].ID(), p["web"].ID(), p["app"].ID()}
	if diff := cmp.Diff(want, graph.Order()); diff != "" {
		t.Errorf("Order() mismatch (-want +got):\n%s", diff)
	}
}

func TestSaveDependenciesReplacesPrevious(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "util", "api")
	provider := NewTransactionProvider(db)
	for _, dep := range []string{"core", "util"} {
		err := provider.Transact(t.Context(), func(a usecase.Adapters) error {
			return setDependencies(t.Context(), a, p["api"].ID(), p[dep].ID())
		})
		if err != nil {
			t.Fatalf("set dependency %s: %v", dep, err)
		}
	}

	got, err := NewProjects(db).ByID(t.Context(), p["api"].ID())
	if err != nil {
		t.Fatalf("ByID() error: %v", err)
	}

	if diff := cmp.Diff([]uuid.UUID{p["util"].ID()}, got.DependsOn()); diff != "" {
		t.Errorf("DependsOn() mismatch (-want +got):\n%s", diff)
	}
}

func TestConcurrentSetDependenciesCannotCreateCycle(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "a", "b")
	provider := NewTransactionProvider(db)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	pairs := [][2]string{{"a", "b"}, {"b", "a"}}
	for i, pair := range pairs {
		wg.Go(func() {
			errs[i] = provider.Transact(t.Context(), func(a usecase.Adapters) error {
				return setDependencies(t.Context(), a, p[pair[0]].ID(), p[pair[1]].ID())
			})
		})
	}
	wg.Wait()

	var cycles, successes int
	for _, err := range errs {
		switch {
		case errors.Is(err, project.ErrCycle):
			cycles++
		case err == nil:
			successes++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if cycles != 1 || successes != 1 {
		t.Errorf("cycles = %d, successes = %d, want 1 and 1", cycles, successes)
	}
}

func TestRemoveWithDependents(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	provider := NewTransactionProvider(db)
	err := provider.Transact(t.Context(), func(a usecase.Adapters) error {
		return setDependencies(t.Context(), a, p["api"].ID(), p["core"].ID())
	})
	if err != nil {
		t.Fatalf("set dependencies: %v", err)
	}

	err = provider.Transact(t.Context(), func(a usecase.Adapters) error {
		return a.Projects.Remove(t.Context(), p["core"].ID())
	})

	if !errors.Is(err, project.ErrHasDependents) {
		t.Errorf("Remove() error = %v, want %v", err, project.ErrHasDependents)
	}
}

func TestRemoveDeletesProjectAndItsDependencies(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	provider := NewTransactionProvider(db)
	err := provider.Transact(t.Context(), func(a usecase.Adapters) error {
		if err := setDependencies(t.Context(), a, p["api"].ID(), p["core"].ID()); err != nil {
			return err
		}
		return a.Projects.Remove(t.Context(), p["api"].ID())
	})
	if err != nil {
		t.Fatalf("Remove() error: %v", err)
	}

	_, err = NewProjects(db).ByID(t.Context(), p["api"].ID())
	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("ByID() error = %v, want %v", err, project.ErrNotFound)
	}
}

func TestRemoveMissingIsNotFound(t *testing.T) {
	db := testDB(t)

	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		return a.Projects.Remove(t.Context(), uuid.NewV7())
	})

	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("Remove() error = %v, want %v", err, project.ErrNotFound)
	}
}

func TestUpdateByID(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")["core"]

	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		_, err := a.Projects.UpdateByID(t.Context(), p.ID(), func(p *project.Project) error {
			p.RecordPoll("abc123", nil)
			return nil
		})
		return err
	})
	if err != nil {
		t.Fatalf("UpdateByID() error: %v", err)
	}

	got, err := NewProjects(db).ByID(t.Context(), p.ID())
	if err != nil {
		t.Fatalf("ByID() error: %v", err)
	}
	if got.LastSeenCommit() != "abc123" {
		t.Errorf("LastSeenCommit() = %q, want %q", got.LastSeenCommit(), "abc123")
	}
}

func TestUpdateByIDNotFound(t *testing.T) {
	db := testDB(t)

	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		_, err := a.Projects.UpdateByID(t.Context(), uuid.NewV7(), func(*project.Project) error { return nil })
		return err
	})

	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("UpdateByID() error = %v, want %v", err, project.ErrNotFound)
	}
}

func TestAllReturnsProjectsWithDependencies(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		return setDependencies(t.Context(), a, p["api"].ID(), p["core"].ID())
	})
	if err != nil {
		t.Fatalf("set dependencies: %v", err)
	}

	all, err := NewProjects(db).All(t.Context())
	if err != nil {
		t.Fatalf("All() error: %v", err)
	}

	if len(all) != 2 {
		t.Fatalf("All() returned %d projects, want 2", len(all))
	}
	if all[0].Name().String() != "api" || all[1].Name().String() != "core" {
		t.Errorf("All() order = %s, %s, want api, core", all[0].Name(), all[1].Name())
	}
	if diff := cmp.Diff([]uuid.UUID{p["core"].ID()}, all[0].DependsOn()); diff != "" {
		t.Errorf("api DependsOn() mismatch (-want +got):\n%s", diff)
	}
}

func TestTransactionRollsBackProjects(t *testing.T) {
	db := testDB(t)
	errBoom := errors.New("boom")

	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		if err := a.Projects.Add(t.Context(), newTestProject(t, "core")); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) {
		t.Fatalf("Transact() error = %v, want %v", err, errBoom)
	}

	all, err := NewProjects(db).All(t.Context())
	if err != nil {
		t.Fatalf("All() error: %v", err)
	}
	if len(all) != 0 {
		t.Errorf("All() returned %d projects, want 0", len(all))
	}
}
