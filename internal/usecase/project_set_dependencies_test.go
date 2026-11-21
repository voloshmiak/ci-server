package usecase_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestSetDependenciesSaves(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	api := tx.addProject(t, "api", nil)
	view, err := usecase.NewSetDependencies(tx).Execute(t.Context(), usecase.DependencyChange{
		ProjectID: api.ID(),
		DependsOn: []uuid.UUID{core.ID()},
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	want := []uuid.UUID{core.ID()}
	if diff := cmp.Diff(want, view.DependsOn); diff != "" {
		t.Errorf("view.DependsOn mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(want, tx.projects.byID[api.ID()].DependsOn()); diff != "" {
		t.Errorf("stored DependsOn mismatch (-want +got):\n%s", diff)
	}
}

func TestSetDependenciesRejectsCycle(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	api := tx.addProject(t, "api", nil, core)
	_, err := usecase.NewSetDependencies(tx).Execute(t.Context(), usecase.DependencyChange{
		ProjectID: core.ID(),
		DependsOn: []uuid.UUID{api.ID()},
	})
	if _, ok := errors.AsType[*project.CycleError](err); !ok {
		t.Fatalf("Execute() error = %v, want *project.CycleError", err)
	}
	if got := tx.projects.byID[core.ID()].DependsOn(); len(got) != 0 {
		t.Errorf("stored core DependsOn = %v, want none", got)
	}
	if diff := cmp.Diff([]uuid.UUID{core.ID()}, tx.projects.byID[api.ID()].DependsOn()); diff != "" {
		t.Errorf("stored api DependsOn mismatch (-want +got):\n%s", diff)
	}
}

func TestSetDependenciesUnknown(t *testing.T) {
	tx := newFakeTx()
	api := tx.addProject(t, "api", nil)
	uc := usecase.NewSetDependencies(tx)

	_, err := uc.Execute(t.Context(), usecase.DependencyChange{ProjectID: api.ID(), DependsOn: []uuid.UUID{uuid.NewV7()}})
	if !errors.Is(err, project.ErrUnknownDependency) {
		t.Errorf("unknown dependency error = %v, want %v", err, project.ErrUnknownDependency)
	}
	_, err = uc.Execute(t.Context(), usecase.DependencyChange{ProjectID: uuid.NewV7()})
	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("unknown project error = %v, want %v", err, project.ErrNotFound)
	}
}
