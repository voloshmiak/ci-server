package usecase_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestFetchBuild(t *testing.T) {
	tx := newFakeTx()
	b := newBuild(t, tx.addProject(t, "core", nil))
	steps := []build.Step{{Name: "compile", Status: "success"}}
	reader := &fakeReader{
		builds: []*build.Build{b},
		steps:  map[uuid.UUID][]build.Step{b.ID(): steps},
		causes: map[uuid.UUID]string{b.RunID(): "manual"},
	}
	view, err := usecase.NewFetchBuild(reader).Execute(t.Context(), b.ID())
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	want := usecase.BuildView{
		ID:          b.ID(),
		RunID:       b.RunID(),
		ProjectID:   b.ProjectID(),
		ProjectName: "core",
		Commit:      "abc123",
		Cause:       "manual",
		Status:      build.StatusQueued,
		QueuedAt:    b.QueuedAt(),
		Steps:       steps,
	}
	if diff := cmp.Diff(want, view); diff != "" {
		t.Errorf("view mismatch (-want +got):\n%s", diff)
	}
}

func TestFetchBuildNotFound(t *testing.T) {
	_, err := usecase.NewFetchBuild(&fakeReader{}).Execute(t.Context(), uuid.NewV7())
	if !errors.Is(err, build.ErrNotFound) {
		t.Errorf("Execute() error = %v, want %v", err, build.ErrNotFound)
	}
}
