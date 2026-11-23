package usecase_test

import (
	"errors"
	"testing"
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestFinishFailureSkipsDependents(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())

	d.finish(t, core, "w1", false)

	if got := d.tx.builds.forProject(d.core.ID()); got.Status() != build.StatusFailed || got.Reason() != "done" {
		t.Errorf("core = %q/%q, want failed/done", got.Status(), got.Reason())
	}
	if got := d.tx.builds.forProject(d.app.ID()).Status(); got != build.StatusSkipped {
		t.Errorf("app status = %q, want skipped", got)
	}
}

func TestFinishByAnotherWorkerIsRejected(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())

	err := usecase.NewFinishBuild(d.tx, usecase.NewCoordinator()).Execute(t.Context(), usecase.FinishInput{
		BuildID: core.BuildID, WorkerID: "intruder", Success: true,
	})

	if !errors.Is(err, build.ErrLeaseLost) {
		t.Errorf("Execute() error = %v, want build.ErrLeaseLost", err)
	}
	if got := d.tx.builds.forProject(d.core.ID()).Status(); got != build.StatusRunning {
		t.Errorf("core status = %q, want running", got)
	}
}

func TestFinishLocksGraphBeforeUpdatingBuild(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())
	locksAtUpdate := -1
	d.tx.builds.onUpdate = func() {
		if locksAtUpdate < 0 {
			locksAtUpdate = d.tx.projects.graphCalls
		}
	}
	graphCallsBefore := d.tx.projects.graphCalls

	d.finish(t, core, "w1", true)

	if locksAtUpdate <= graphCallsBefore {
		t.Errorf("graph locked %d times before the build update, want at least 1", locksAtUpdate-graphCallsBefore)
	}
}
