package build

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"
)

var t0 = time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)

func newBuild(t *testing.T) *Build {
	t.Helper()
	deps := []DepRef{{ProjectID: uuid.New(), Name: "core", RepoURL: "https://example.com/core.git", Commit: "abc"}}
	return New(uuid.New(), uuid.New(), "app", "https://example.com/app.git", "main", "def", deps)
}

func TestNewIsQueued(t *testing.T) {
	b := newBuild(t)
	if b.Status() != StatusQueued {
		t.Fatalf("status = %s", b.Status())
	}
	if b.ID() == (uuid.UUID{}) {
		t.Fatal("empty id")
	}
}

func TestStartRecordsWorker(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	if s.WorkerID != "w1" || s.Status != StatusRunning {
		t.Fatalf("snapshot = %+v", s)
	}
	if s.StartedAt == nil || !s.StartedAt.Equal(t0) || s.HeartbeatAt == nil || !s.HeartbeatAt.Equal(t0) {
		t.Fatalf("times = %v %v", s.StartedAt, s.HeartbeatAt)
	}
}

func TestInvalidTransitionChangesNothing(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	before := b.Snapshot()
	if err := b.Start("w2", t0.Add(time.Second)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v", err)
	}
	if err := b.Skip("x", t0.Add(time.Second)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("err = %v", err)
	}
	if diff := cmp.Diff(before, b.Snapshot()); diff != "" {
		t.Fatal(diff)
	}
	if len(b.Events()) != 2 {
		t.Fatalf("events = %d", len(b.Events()))
	}
}

func TestFinishByOtherWorkerIsLeaseLost(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	if err := b.Finish("w2", true, "", t0.Add(time.Second)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("err = %v", err)
	}
	if b.Status() != StatusRunning {
		t.Fatalf("status = %s", b.Status())
	}
}

func TestHeartbeatAfterFinishIsLeaseLost(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	if err := b.Finish("w1", true, "", t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := b.Heartbeat("w1", t0.Add(2*time.Second)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("err = %v", err)
	}
	if err := b.Finish("w1", true, "", t0.Add(2*time.Second)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("err = %v", err)
	}
}

func TestHeartbeatUpdatesTime(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	if err := b.Heartbeat("w1", t0.Add(10*time.Second)); err != nil {
		t.Fatal(err)
	}
	if hb := b.HeartbeatAt(); hb == nil || !hb.Equal(t0.Add(10*time.Second)) {
		t.Fatalf("heartbeat = %v", hb)
	}
	if err := b.Heartbeat("w2", t0.Add(11*time.Second)); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("err = %v", err)
	}
}

func TestFinishSetsReasonAndFinishedAt(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	if err := b.Finish("w1", false, "step failed", t0.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	if s.Status != StatusFailed || s.Reason != "step failed" {
		t.Fatalf("snapshot = %+v", s)
	}
	if s.FinishedAt == nil || !s.FinishedAt.Equal(t0.Add(5*time.Second)) {
		t.Fatalf("finishedAt = %v", s.FinishedAt)
	}
}

func TestSkip(t *testing.T) {
	b := newBuild(t)
	if err := b.Skip("dependency failed", t0); err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	if s.Status != StatusSkipped || s.Reason != "dependency failed" || s.FinishedAt == nil {
		t.Fatalf("snapshot = %+v", s)
	}
}

func TestExpire(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	if b.Expire(t0.Add(59*time.Second), 60*time.Second) {
		t.Fatal("expired too early")
	}
	if !b.Expire(t0.Add(61*time.Second), 60*time.Second) {
		t.Fatal("did not expire")
	}
	if b.Status() != StatusFailed || b.Reason() != "worker unavailable" {
		t.Fatalf("status = %s reason = %q", b.Status(), b.Reason())
	}
	if b.Expire(t0.Add(120*time.Second), 60*time.Second) {
		t.Fatal("expired twice")
	}
	if f := b.FinishedAt(); f == nil || !f.Equal(t0.Add(61*time.Second)) {
		t.Fatalf("finishedAt = %v", f)
	}
}

func TestExpireIgnoresQueued(t *testing.T) {
	if newBuild(t).Expire(t0.Add(time.Hour), time.Second) {
		t.Fatal("queued build expired")
	}
}

func TestEventsRecordEachTransition(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	if err := b.Finish("w1", false, "boom", t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	events := b.Events()
	if len(events) != 3 {
		t.Fatalf("events = %d", len(events))
	}
	want := []Status{StatusQueued, StatusRunning, StatusFailed}
	for i, e := range events {
		sc, ok := e.(StatusChanged)
		if !ok {
			t.Fatalf("event %d is %T", i, e)
		}
		if sc.Status != want[i] || sc.RunID != b.RunID() || sc.ProjectID != b.ProjectID() {
			t.Fatalf("event %d = %+v", i, sc)
		}
		if sc.Meta().AggregateID != b.ID() {
			t.Fatalf("aggregate id = %s", sc.Meta().AggregateID)
		}
		if version := sc.Meta().ID.String()[14]; version != '7' {
			t.Fatalf("event id %s has version %c, want 7", sc.Meta().ID, version)
		}
	}
}

func TestRestoreRoundTrip(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	restored, err := Restore(b.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(b.Snapshot(), restored.Snapshot()); diff != "" {
		t.Fatal(diff)
	}
	if err := restored.Finish("w1", true, "", t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRejectsUnknownStatus(t *testing.T) {
	s := newBuild(t).Snapshot()
	s.Status = "bogus"
	if _, err := Restore(s); err == nil {
		t.Fatal("expected error")
	}
}

func TestDepsAreCloned(t *testing.T) {
	b := newBuild(t)
	deps := b.Deps()
	deps[0].Name = "changed"
	if b.Deps()[0].Name != "core" {
		t.Fatal("deps mutated")
	}
}

func TestNewRun(t *testing.T) {
	initiator := uuid.New()
	r := NewRun(initiator, CauseManual)
	if r.InitiatorID != initiator || r.Cause != "manual" || r.ID == (uuid.UUID{}) || r.CreatedAt.IsZero() {
		t.Fatalf("run = %+v", r)
	}
}

func TestHeartbeatOnQueuedIsLeaseLost(t *testing.T) {
	b := newBuild(t)
	if err := b.Heartbeat("", t0); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("err = %v", err)
	}
	if b.HeartbeatAt() != nil {
		t.Fatal("heartbeat set on queued build")
	}
}

func TestTimePointersAreNotShared(t *testing.T) {
	b := newBuild(t)
	if err := b.Start("w1", t0); err != nil {
		t.Fatal(err)
	}
	*b.StartedAt() = t0.Add(time.Hour)
	*b.HeartbeatAt() = t0.Add(time.Hour)
	s := b.Snapshot()
	*s.StartedAt = t0.Add(2 * time.Hour)
	if !b.StartedAt().Equal(t0) || !b.HeartbeatAt().Equal(t0) {
		t.Fatal("build mutated through returned pointer")
	}
	restored, err := Restore(b.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	snap := b.Snapshot()
	*snap.HeartbeatAt = t0.Add(3 * time.Hour)
	if !restored.HeartbeatAt().Equal(t0) {
		t.Fatal("restored build shares pointer with snapshot")
	}
}
