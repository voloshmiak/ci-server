package usecase_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestHeartbeatRefreshesLease(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	started := time.Now().UTC().Add(-time.Minute)
	core := d.lease(t, "w1", started)

	err := usecase.NewHeartbeat(d.tx).Execute(t.Context(), usecase.BuildReport{BuildID: core.BuildID, WorkerID: "w1"})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	beat := d.tx.builds.forProject(d.core.ID()).HeartbeatAt()
	if beat == nil || !beat.After(started) {
		t.Errorf("heartbeat = %v, want after %v", beat, started)
	}
}

func TestHeartbeatRejectsForeignWorker(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())

	err := usecase.NewHeartbeat(d.tx).Execute(t.Context(), usecase.BuildReport{BuildID: core.BuildID, WorkerID: "w2"})

	if !errors.Is(err, build.ErrLeaseLost) {
		t.Errorf("Execute() error = %v, want build.ErrLeaseLost", err)
	}
}

func TestHeartbeatUnknownBuild(t *testing.T) {
	d := newDiamond(t)
	err := usecase.NewHeartbeat(d.tx).Execute(t.Context(), usecase.BuildReport{BuildID: uuid.NewV7(), WorkerID: "w1"})
	if !errors.Is(err, build.ErrNotFound) {
		t.Errorf("Execute() error = %v, want build.ErrNotFound", err)
	}
}
