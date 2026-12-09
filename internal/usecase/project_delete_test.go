package usecase_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestDeleteProject(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*testing.T, *fakeTx) uuid.UUID
		wantErr error
		removed bool
	}{
		{
			name: "has dependents",
			prepare: func(t *testing.T, tx *fakeTx) uuid.UUID {
				core := tx.addProject(t, "core", nil)
				tx.addProject(t, "api", nil, core)
				return core.ID()
			},
			wantErr: project.ErrHasDependents,
		},
		{
			name: "active build",
			prepare: func(t *testing.T, tx *fakeTx) uuid.UUID {
				core := tx.addProject(t, "core", nil)
				tx.builds.active = map[uuid.UUID]bool{core.ID(): true}
				return core.ID()
			},
			wantErr: project.ErrBuildActive,
		},
		{
			name: "unknown",
			prepare: func(t *testing.T, tx *fakeTx) uuid.UUID {
				return uuid.NewV7()
			},
			wantErr: project.ErrNotFound,
		},
		{
			name: "free",
			prepare: func(t *testing.T, tx *fakeTx) uuid.UUID {
				return tx.addProject(t, "core", nil).ID()
			},
			removed: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := newFakeTx()
			id := tt.prepare(t, tx)
			before := len(tx.projects.byID)
			err := usecase.NewDeleteProject(tx).Execute(t.Context(), id)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Execute() error = %v, want %v", err, tt.wantErr)
			}
			_, stored := tx.projects.byID[id]
			if tt.removed && (stored || len(tx.projects.byID) != before-1) {
				t.Errorf("project was not removed")
			}
			if !tt.removed && len(tx.projects.byID) != before {
				t.Errorf("stored projects = %d, want %d", len(tx.projects.byID), before)
			}
		})
	}
}

func TestDeleteProjectLeavesStateOnFailedTransaction(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	tx.addProject(t, "api", nil, core)
	_ = usecase.NewDeleteProject(tx).Execute(t.Context(), core.ID())
	if _, ok := tx.projects.byID[core.ID()]; !ok {
		t.Error("core was removed despite the failed transaction")
	}
}
