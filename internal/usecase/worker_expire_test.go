package usecase_test

import (
	"errors"
	"testing"
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const leaseTimeout = 60 * time.Second

func TestExpireWorkers(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	now := time.Now().UTC()
	d.lease(t, "w1", now)
	expire := usecase.NewExpireWorkers(d.tx, usecase.NewCoordinator(), leaseTimeout)

	n, err := expire.Execute(t.Context(), now.Add(59*time.Second))
	if err != nil || n != 0 {
		t.Fatalf("Execute(+59s) = %d, %v, want 0, nil", n, err)
	}
	if got := d.tx.builds.forProject(d.core.ID()).Status(); got != build.StatusRunning {
		t.Fatalf("core status after +59s = %q, want running", got)
	}

	n, err = expire.Execute(t.Context(), now.Add(61*time.Second))
	if err != nil || n != 1 {
		t.Fatalf("Execute(+61s) = %d, %v, want 1, nil", n, err)
	}
	core := d.tx.builds.forProject(d.core.ID())
	if core.Status() != build.StatusFailed || core.Reason() != "worker unavailable" {
		t.Errorf("core = %q/%q, want failed/worker unavailable", core.Status(), core.Reason())
	}
	for _, p := range []string{"api", "web", "app"} {
		for _, b := range d.tx.builds.all() {
			if b.ProjectName() == p && b.Status() != build.StatusSkipped {
				t.Errorf("%s status = %q, want skipped", p, b.Status())
			}
		}
	}
}

func TestLateReportRejected(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	now := time.Now().UTC()
	core := d.lease(t, "w1", now)
	if _, err := usecase.NewExpireWorkers(d.tx, usecase.NewCoordinator(), leaseTimeout).Execute(t.Context(), now.Add(61*time.Second)); err != nil {
		t.Fatalf("Expire error: %v", err)
	}

	finish := usecase.NewFinishBuild(d.tx, usecase.NewCoordinator()).Execute(t.Context(), usecase.FinishInput{
		BuildID: core.BuildID, WorkerID: "w1", Success: true,
	})
	beat := usecase.NewHeartbeat(d.tx).Execute(t.Context(), usecase.BuildReport{BuildID: core.BuildID, WorkerID: "w1"})
	logs := usecase.NewAppendLog(d.tx).Execute(t.Context(), usecase.LogInput{BuildID: core.BuildID, WorkerID: "w1", Seq: 1, Text: "late"})

	for name, err := range map[string]error{"finish": finish, "heartbeat": beat, "log": logs} {
		if !errors.Is(err, build.ErrLeaseLost) {
			t.Errorf("%s error = %v, want build.ErrLeaseLost", name, err)
		}
	}
	if got := d.tx.builds.forProject(d.core.ID()).Status(); got != build.StatusFailed {
		t.Errorf("core status = %q, want failed", got)
	}
}

func TestExpireLocksGraphBeforeUpdatingBuild(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	now := time.Now().UTC()
	d.lease(t, "w1", now)
	locksAtUpdate := -1
	d.tx.builds.onUpdate = func() {
		if locksAtUpdate < 0 {
			locksAtUpdate = d.tx.projects.graphCalls
		}
	}
	graphCallsBefore := d.tx.projects.graphCalls

	_, err := usecase.NewExpireWorkers(d.tx, usecase.NewCoordinator(), leaseTimeout).Execute(t.Context(), now.Add(2*leaseTimeout))
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if locksAtUpdate <= graphCallsBefore {
		t.Errorf("graph locked %d times before the build update, want at least 1", locksAtUpdate-graphCallsBefore)
	}
}
