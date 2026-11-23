package usecase_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func newPoll(d diamond) *usecase.PollRepositories {
	trigger := usecase.NewTriggerRun(d.tx, d.tx.projects, d.heads, usecase.NewCoordinator())
	return usecase.NewPollRepositories(d.tx.projects, d.heads, trigger, d.tx)
}

func TestPollTriggersOnNewCommit(t *testing.T) {
	d := newDiamond(t)

	if err := newPoll(d).Execute(t.Context()); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if len(d.tx.builds.runs) == 0 {
		t.Fatal("no run was triggered")
	}
	for _, run := range d.tx.builds.runs {
		if run.Cause != build.CausePoll {
			t.Errorf("run cause = %q, want poll", run.Cause)
		}
	}
	for _, p := range []*project.Project{d.core, d.api, d.web, d.app} {
		if d.tx.builds.forProject(p.ID()) == nil {
			t.Errorf("%s has no build after polling", p.Name())
		}
	}
}

func TestPollTriggersWhenCommitChanged(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	_, _ = tx.projects.UpdateByID(t.Context(), core.ID(), func(p *project.Project) error {
		p.RecordPoll("c1", nil)
		return nil
	})
	heads := &fakeHeads{commits: map[string]string{core.RepoURL().String(): "c2"}}
	trigger := usecase.NewTriggerRun(tx, tx.projects, heads, usecase.NewCoordinator())

	if err := usecase.NewPollRepositories(tx.projects, heads, trigger, tx).Execute(t.Context()); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if got := len(tx.builds.runs); got != 1 {
		t.Errorf("runs = %d, want 1", got)
	}
	got, _ := tx.projects.ByID(t.Context(), core.ID())
	if got.LastSeenCommit() != "c2" {
		t.Errorf("LastSeenCommit = %q, want c2", got.LastSeenCommit())
	}
}

func TestPollSkipsUnchangedCommit(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	_, _ = tx.projects.UpdateByID(t.Context(), core.ID(), func(p *project.Project) error {
		p.RecordPoll("c1", nil)
		return nil
	})
	heads := &fakeHeads{commits: map[string]string{core.RepoURL().String(): "c1"}}
	trigger := usecase.NewTriggerRun(tx, tx.projects, heads, usecase.NewCoordinator())

	if err := usecase.NewPollRepositories(tx.projects, heads, trigger, tx).Execute(t.Context()); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if got := len(tx.builds.runs); got != 0 {
		t.Errorf("runs = %d, want 0", got)
	}
}

func TestPollHoldsWhileActive(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	heads := &fakeHeads{commits: map[string]string{core.RepoURL().String(): "c1"}}
	tx.builds.active = map[uuid.UUID]bool{core.ID(): true}
	trigger := usecase.NewTriggerRun(tx, tx.projects, heads, usecase.NewCoordinator())

	if err := usecase.NewPollRepositories(tx.projects, heads, trigger, tx).Execute(t.Context()); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if got := len(tx.builds.runs); got != 0 {
		t.Errorf("runs = %d, want 0", got)
	}
	got, _ := tx.projects.ByID(t.Context(), core.ID())
	if got.LastSeenCommit() != "" {
		t.Errorf("LastSeenCommit = %q, want unchanged empty", got.LastSeenCommit())
	}
}

func TestPollRecordsErrorAndContinues(t *testing.T) {
	d := newDiamond(t)
	d.heads.errs = map[string]error{d.api.RepoURL().String(): errors.New("unreachable")}

	if err := newPoll(d).Execute(t.Context()); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	api, _ := d.tx.projects.ByID(t.Context(), d.api.ID())
	if api.LastPollError() != "unreachable" {
		t.Errorf("api LastPollError = %q, want unreachable", api.LastPollError())
	}
	if got := len(d.tx.builds.runs); got == 0 {
		t.Error("polling did not continue past the failing project")
	}
}

func TestPollVisitsUpstreamFirst(t *testing.T) {
	d := newDiamond(t)

	if err := newPoll(d).Execute(t.Context()); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if want := d.core.RepoURL().String(); d.heads.calls[0] != want {
		t.Errorf("first polled repository = %q, want %q", d.heads.calls[0], want)
	}
	if got := len(d.tx.builds.runs); got != 1 {
		t.Errorf("runs = %d, want 1 run covering the whole graph", got)
	}
}

type busyTrigger struct{}

func (busyTrigger) Execute(context.Context, usecase.RunRequest) (uuid.UUID, error) {
	return uuid.UUID{}, usecase.ErrAlreadyActive
}

func TestPollIgnoresAlreadyActivePlan(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	heads := &fakeHeads{commits: map[string]string{core.RepoURL().String(): "c1"}}

	if err := usecase.NewPollRepositories(tx.projects, heads, busyTrigger{}, tx).Execute(t.Context()); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
}
