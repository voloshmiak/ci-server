package usecase_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestReportStepStoresStep(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())
	step := build.Step{Name: "test", Status: "success", Duration: time.Second}

	err := usecase.NewReportStep(d.tx).Execute(t.Context(), usecase.StepInput{BuildID: core.BuildID, WorkerID: "w1", Step: step})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if diff := cmp.Diff([]build.Step{step}, d.tx.builds.steps[core.BuildID]); diff != "" {
		t.Errorf("steps mismatch (-want +got):\n%s", diff)
	}
}

func TestReportStepRejectsForeignWorker(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())

	err := usecase.NewReportStep(d.tx).Execute(t.Context(), usecase.StepInput{BuildID: core.BuildID, WorkerID: "w2"})

	if !errors.Is(err, build.ErrLeaseLost) {
		t.Errorf("Execute() error = %v, want build.ErrLeaseLost", err)
	}
	if len(d.tx.builds.steps[core.BuildID]) != 0 {
		t.Error("step from foreign worker was stored")
	}
}
