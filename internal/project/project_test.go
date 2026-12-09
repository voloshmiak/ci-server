package project_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/voloshmiak/ci-server/internal/project"
)

func newProject(t *testing.T) *project.Project {
	t.Helper()
	name, err := project.NewName("core")
	if err != nil {
		t.Fatal(err)
	}
	repo, err := project.NewRepoURL("https://github.com/a/b.git")
	if err != nil {
		t.Fatal(err)
	}
	branch, err := project.NewBranch("")
	if err != nil {
		t.Fatal(err)
	}
	return project.New(name, repo, branch, nil)
}

func TestRecordPoll(t *testing.T) {
	p := newProject(t)

	p.RecordPoll("abc", nil)
	if p.LastSeenCommit() != "abc" || p.LastPollError() != "" {
		t.Fatalf("after success: commit=%q err=%q", p.LastSeenCommit(), p.LastPollError())
	}

	p.RecordPoll("", errors.New("boom"))
	if p.LastSeenCommit() != "abc" || p.LastPollError() != "boom" {
		t.Fatalf("after failure: commit=%q err=%q", p.LastSeenCommit(), p.LastPollError())
	}

	p.RecordPoll("def", nil)
	if p.LastSeenCommit() != "def" || p.LastPollError() != "" {
		t.Fatalf("after recovery: commit=%q err=%q", p.LastSeenCommit(), p.LastPollError())
	}
}

func TestNewAssignsIdentity(t *testing.T) {
	p := newProject(t)
	if p.ID() == (uuid.Nil()) {
		t.Error("ID is zero")
	}
	if p.CreatedAt().IsZero() || p.CreatedAt().Location() != time.UTC {
		t.Errorf("CreatedAt = %v", p.CreatedAt())
	}
	if p.Branch().String() != "main" {
		t.Errorf("Branch = %q", p.Branch())
	}
}

func TestSnapshotRestoreRoundTrip(t *testing.T) {
	dep := uuid.NewV7()
	product := uuid.NewV7()
	want := project.Snapshot{
		ID:             uuid.NewV7(),
		Name:           project.RestoreName("api"),
		RepoURL:        project.RestoreRepoURL("https://github.com/a/b.git"),
		Branch:         project.RestoreBranch("main"),
		ProductID:      &product,
		DependsOn:      []uuid.UUID{dep},
		LastSeenCommit: "abc",
		LastPollError:  "boom",
		CreatedAt:      time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC),
	}
	got := project.Restore(want)
	if diff := cmp.Diff(want, got.Snapshot(), cmpopts.EquateComparable(project.Name{}, project.RepoURL{}, project.Branch{})); diff != "" {
		t.Errorf("snapshot mismatch (-want +got):\n%s", diff)
	}
}

func TestDependsOnReturnsClone(t *testing.T) {
	dep := uuid.NewV7()
	p := project.Restore(project.Snapshot{DependsOn: []uuid.UUID{dep}})
	p.DependsOn()[0] = uuid.Nil()
	if p.DependsOn()[0] != dep {
		t.Error("DependsOn exposes internal slice")
	}
}

func TestNewProduct(t *testing.T) {
	name, err := project.NewName("welcome")
	if err != nil {
		t.Fatal(err)
	}
	p := project.NewProduct(name)
	s := p.Snapshot()
	if s.ID == (uuid.Nil()) || s.Name != name || s.CreatedAt.IsZero() {
		t.Errorf("snapshot = %+v", s)
	}
	if got := project.RestoreProduct(s); got.ID() != s.ID || got.Name() != name {
		t.Errorf("restored = %+v", got)
	}
}
