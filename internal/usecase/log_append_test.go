package usecase_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestAppendLogStoresChunk(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())

	err := usecase.NewAppendLog(d.tx).Execute(t.Context(), usecase.LogInput{
		BuildID: core.BuildID, WorkerID: "w1", Seq: 1, Text: "hello\n",
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	want := []build.LogChunk{{Seq: 1, Text: "hello\n"}}
	if diff := cmp.Diff(want, d.tx.logs.chunks[core.BuildID]); diff != "" {
		t.Errorf("chunks mismatch (-want +got):\n%s", diff)
	}
}

func TestAppendLogRejectsForeignWorker(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	core := d.lease(t, "w1", time.Now())

	err := usecase.NewAppendLog(d.tx).Execute(t.Context(), usecase.LogInput{
		BuildID: core.BuildID, WorkerID: "w2", Seq: 1, Text: "x",
	})

	if !errors.Is(err, build.ErrLeaseLost) {
		t.Errorf("Execute() error = %v, want build.ErrLeaseLost", err)
	}
	if len(d.tx.logs.chunks[core.BuildID]) != 0 {
		t.Error("chunk from foreign worker was stored")
	}
}

func TestAppendLogRejectsQueuedBuild(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	queued := d.tx.builds.forProject(d.core.ID())

	err := usecase.NewAppendLog(d.tx).Execute(t.Context(), usecase.LogInput{BuildID: queued.ID(), WorkerID: "w1", Seq: 1})

	if !errors.Is(err, build.ErrLeaseLost) {
		t.Errorf("Execute() error = %v, want build.ErrLeaseLost", err)
	}
}
