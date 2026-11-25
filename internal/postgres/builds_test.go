package postgres

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

var buildOptions = []cmp.Option{
	cmpopts.EquateApproxTime(time.Millisecond),
}

func newTestBuild(run build.Run, p *project.Project, deps ...*project.Project) *build.Build {
	refs := make([]build.DepRef, 0, len(deps))
	for _, d := range deps {
		refs = append(refs, build.DepRef{ProjectID: d.ID(), Name: d.Name().String(), RepoURL: d.RepoURL().String(), Commit: "dep-" + d.Name().String()})
	}
	return build.New(run.ID, p.ID(), p.Name().String(), p.RepoURL().String(), p.Branch().String(), "commit-"+p.Name().String(), refs)
}

func addSingleBuild(t *testing.T, db *Database, p *project.Project) *build.Build {
	t.Helper()
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	b := newTestBuild(run, p)
	addRunWith(t, db, run, b)
	return b
}

func addRunWith(t *testing.T, db *Database, run build.Run, builds ...*build.Build) {
	t.Helper()
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		return a.Builds.AddRun(t.Context(), run, builds)
	})
	if err != nil {
		t.Fatalf("AddRun() error: %v", err)
	}
}

func leaseNext(t *testing.T, db *Database) *build.Build {
	t.Helper()
	var leased *build.Build
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		next, err := a.Builds.NextLeasable(t.Context())
		if err != nil || next == nil {
			return err
		}
		leased, err = a.Builds.UpdateByID(t.Context(), next.ID(), func(b *build.Build) error {
			return b.Start("worker-1", time.Now().UTC())
		})
		return err
	})
	if err != nil {
		t.Fatalf("lease next: %v", err)
	}
	return leased
}

func finishBuild(t *testing.T, db *Database, id uuid.UUID, success bool) {
	t.Helper()
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		_, err := a.Builds.UpdateByID(t.Context(), id, func(b *build.Build) error {
			return b.Finish("worker-1", success, "", time.Now().UTC())
		})
		return err
	})
	if err != nil {
		t.Fatalf("finish build: %v", err)
	}
}

func leasedProject(t *testing.T, b *build.Build) uuid.UUID {
	t.Helper()
	if b == nil {
		t.Fatal("leased build is nil, want a build")
	}
	return b.ProjectID()
}

func TestLeaseRespectsDependencies(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api", "web", "app")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	addRunWith(t, db, run,
		newTestBuild(run, p["core"]),
		newTestBuild(run, p["api"], p["core"]),
		newTestBuild(run, p["web"], p["core"]),
		newTestBuild(run, p["app"], p["api"], p["web"]),
	)

	core := leaseNext(t, db)
	if got := leasedProject(t, core); got != p["core"].ID() {
		t.Fatalf("first lease project = %v, want core %v", got, p["core"].ID())
	}
	if second := leaseNext(t, db); second != nil {
		t.Fatalf("second lease = %v, want nil while core runs", second.ProjectName())
	}
	finishBuild(t, db, core.ID(), true)

	first := leaseNext(t, db)
	second := leaseNext(t, db)
	got := []uuid.UUID{leasedProject(t, first), leasedProject(t, second)}
	want := []uuid.UUID{p["api"].ID(), p["web"].ID()}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("leased projects mismatch (-want +got):\n%s", diff)
	}
	if third := leaseNext(t, db); third != nil {
		t.Errorf("third lease = %v, want nil while app waits", third.ProjectName())
	}
}

func TestLeaseTreatsDependencyOutsideRunAsSatisfied(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	addRunWith(t, db, run, newTestBuild(run, p["api"], p["core"]))

	got := leaseNext(t, db)

	if leasedProject(t, got) != p["api"].ID() {
		t.Errorf("leased project = %v, want api", got.ProjectName())
	}
}

func TestLeaseBlocksOnFailedDependency(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	addRunWith(t, db, run, newTestBuild(run, p["core"]), newTestBuild(run, p["api"], p["core"]))
	finishBuild(t, db, leaseNext(t, db).ID(), false)

	if got := leaseNext(t, db); got != nil {
		t.Errorf("lease = %v, want nil after failed dependency", got.ProjectName())
	}
}

func TestLeaseSerializesProject(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	first := addSingleBuild(t, db, p["core"])
	second := addSingleBuild(t, db, p["core"])

	got := leaseNext(t, db)
	if got == nil || got.ID() != first.ID() {
		t.Fatalf("first lease = %v, want %v", got, first.ID())
	}
	if again := leaseNext(t, db); again != nil {
		t.Fatalf("second lease = %v, want nil while the project runs", again.ID())
	}
	finishBuild(t, db, got.ID(), true)

	next := leaseNext(t, db)
	if next == nil || next.ID() != second.ID() {
		t.Errorf("lease after finish = %v, want %v", next, second.ID())
	}
}

func TestLeaseSerializesProjectConcurrently(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	addSingleBuild(t, db, p["core"])
	addSingleBuild(t, db, p["core"])

	var leased atomic.Int32
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
				next, err := a.Builds.NextLeasable(t.Context())
				if err != nil || next == nil {
					return err
				}
				_, err = a.Builds.UpdateByID(t.Context(), next.ID(), func(b *build.Build) error {
					return b.Start("worker", time.Now().UTC())
				})
				if err == nil {
					leased.Add(1)
				}
				return err
			})
			if err != nil {
				t.Errorf("concurrent lease: %v", err)
			}
		})
	}
	wg.Wait()

	if got := leased.Load(); got != 1 {
		t.Errorf("leased %d builds of one project, want exactly 1", got)
	}
}

func TestLeaseSkipsLockedConcurrently(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	addRunWith(t, db, run, newTestBuild(run, p["core"]))

	const workers = 10
	var leased atomic.Int32
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
				next, err := a.Builds.NextLeasable(t.Context())
				if err != nil || next == nil {
					return err
				}
				_, err = a.Builds.UpdateByID(t.Context(), next.ID(), func(b *build.Build) error {
					return b.Start("worker", time.Now().UTC())
				})
				if err == nil {
					leased.Add(1)
				}
				return err
			})
			if err != nil {
				t.Errorf("concurrent lease: %v", err)
			}
		})
	}
	wg.Wait()

	if got := leased.Load(); got != 1 {
		t.Errorf("leased %d times, want exactly 1", got)
	}
}

func TestBuildRoundTripKeepsDeps(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	queued := newTestBuild(run, p["api"], p["core"])
	addRunWith(t, db, run, queued)
	builds := NewBuilds(db)

	gotQueued, err := builds.ByID(t.Context(), queued.ID())
	if err != nil {
		t.Fatalf("ByID() error: %v", err)
	}
	if diff := cmp.Diff(queued.Snapshot(), gotQueued.Snapshot(), buildOptions...); diff != "" {
		t.Errorf("queued snapshot mismatch (-want +got):\n%s", diff)
	}

	leased := leaseNext(t, db)
	finishBuild(t, db, leased.ID(), true)
	gotDone, err := builds.ByID(t.Context(), queued.ID())
	if err != nil {
		t.Fatalf("ByID() after finish error: %v", err)
	}
	snapshot := gotDone.Snapshot()
	if snapshot.Status != build.StatusSuccess || snapshot.StartedAt == nil || snapshot.FinishedAt == nil || snapshot.HeartbeatAt == nil {
		t.Errorf("finished snapshot = %+v, want success with started, finished and heartbeat times", snapshot)
	}
	if snapshot.WorkerID != "worker-1" {
		t.Errorf("WorkerID = %q, want worker-1", snapshot.WorkerID)
	}
	if diff := cmp.Diff(queued.Snapshot().Deps, snapshot.Deps); diff != "" {
		t.Errorf("deps mismatch (-want +got):\n%s", diff)
	}
	if snapshot.ProjectName != "api" || snapshot.Branch != "main" {
		t.Errorf("project fields = %q %q, want api main", snapshot.ProjectName, snapshot.Branch)
	}
}

func TestBuildByIDNotFound(t *testing.T) {
	db := testDB(t)

	_, err := NewBuilds(db).ByID(t.Context(), uuid.NewV7())

	if !errors.Is(err, build.ErrNotFound) {
		t.Errorf("ByID() error = %v, want %v", err, build.ErrNotFound)
	}
}

func TestByProjectNewestFirstWithLimit(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	var ids []uuid.UUID
	for range 3 {
		ids = append(ids, addSingleBuild(t, db, p["core"]).ID())
	}

	got, err := NewBuilds(db).ByProject(t.Context(), p["core"].ID(), 2)
	if err != nil {
		t.Fatalf("ByProject() error: %v", err)
	}

	var gotIDs []uuid.UUID
	for _, b := range got {
		gotIDs = append(gotIDs, b.ID())
	}
	if diff := cmp.Diff([]uuid.UUID{ids[2], ids[1]}, gotIDs); diff != "" {
		t.Errorf("ByProject() ids mismatch (-want +got):\n%s", diff)
	}
}

func TestLatestByProjectAndLastSuccessCommits(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	addSingleBuild(t, db, p["core"])
	leased := leaseNext(t, db)
	finishBuild(t, db, leased.ID(), true)
	addSingleBuild(t, db, p["core"])

	statuses, err := NewBuilds(db).LatestByProject(t.Context())
	if err != nil {
		t.Fatalf("LatestByProject() error: %v", err)
	}
	if diff := cmp.Diff(map[uuid.UUID]build.Status{p["core"].ID(): build.StatusQueued}, statuses); diff != "" {
		t.Errorf("LatestByProject() mismatch (-want +got):\n%s", diff)
	}

	var commits map[uuid.UUID]string
	err = NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		var err error
		commits, err = a.Builds.LastSuccessCommits(t.Context())
		return err
	})
	if err != nil {
		t.Fatalf("LastSuccessCommits() error: %v", err)
	}
	if diff := cmp.Diff(map[uuid.UUID]string{p["core"].ID(): "commit-core"}, commits); diff != "" {
		t.Errorf("LastSuccessCommits() mismatch (-want +got):\n%s", diff)
	}
}

func TestRunningQueuedInRunAndHasActive(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	addRunWith(t, db, run, newTestBuild(run, p["core"]), newTestBuild(run, p["api"], p["core"]))
	leaseNext(t, db)

	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		running, err := a.Builds.Running(t.Context())
		if err != nil {
			return err
		}
		if len(running) != 1 || running[0].ProjectID() != p["core"].ID() {
			t.Errorf("Running() = %d builds, want core only", len(running))
		}
		queued, err := a.Builds.QueuedInRun(t.Context(), run.ID)
		if err != nil {
			return err
		}
		if len(queued) != 1 || queued[0].ProjectID() != p["api"].ID() {
			t.Errorf("QueuedInRun() = %d builds, want api only", len(queued))
		}
		active, err := a.Builds.HasActive(t.Context(), p["api"].ID())
		if err != nil {
			return err
		}
		if !active {
			t.Errorf("HasActive(api) = false, want true")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("transact: %v", err)
	}
}

func TestSaveStepUpsertsAndReads(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core")
	run := build.NewRun(uuid.NewV7(), build.CauseManual)
	b := newTestBuild(run, p["core"])
	addRunWith(t, db, run, b)
	started := time.Now().UTC()
	save := func(s build.Step) {
		err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
			return a.Builds.SaveStep(t.Context(), b.ID(), s)
		})
		if err != nil {
			t.Fatalf("SaveStep() error: %v", err)
		}
	}
	save(build.Step{Name: "test", Status: "running", StartedAt: started.Add(time.Second)})
	save(build.Step{Name: "build", Status: "success", StartedAt: started, Duration: 1500 * time.Millisecond})
	save(build.Step{Name: "test", Status: "success", StartedAt: started.Add(time.Second), Duration: 2 * time.Second})

	got, err := NewBuilds(db).Steps(t.Context(), b.ID())
	if err != nil {
		t.Fatalf("Steps() error: %v", err)
	}

	want := []build.Step{
		{Name: "build", Status: "success", StartedAt: started, Duration: 1500 * time.Millisecond},
		{Name: "test", Status: "success", StartedAt: started.Add(time.Second), Duration: 2 * time.Second},
	}
	if diff := cmp.Diff(want, got, buildOptions...); diff != "" {
		t.Errorf("Steps() mismatch (-want +got):\n%s", diff)
	}
}

func TestRunCausesReturnsCauseOfEachRun(t *testing.T) {
	db := testDB(t)
	p := addProjects(t, db, "core", "api")
	manualRun := build.NewRun(p["core"].ID(), build.CauseManual)
	pollRun := build.NewRun(p["api"].ID(), build.CausePoll)
	addRunWith(t, db, manualRun, newTestBuild(manualRun, p["core"]))
	addRunWith(t, db, pollRun, newTestBuild(pollRun, p["api"]))

	got, err := NewBuilds(db).RunCauses(t.Context(), []uuid.UUID{manualRun.ID, pollRun.ID, uuid.NewV7()})
	if err != nil {
		t.Fatalf("RunCauses() error: %v", err)
	}

	want := map[uuid.UUID]string{manualRun.ID: build.CauseManual, pollRun.ID: build.CausePoll}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("RunCauses() mismatch (-want +got):\n%s", diff)
	}
}

func TestRunCausesWithoutIDs(t *testing.T) {
	db := testDB(t)

	got, err := NewBuilds(db).RunCauses(t.Context(), nil)
	if err != nil {
		t.Fatalf("RunCauses() error: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("RunCauses() = %v, want empty", got)
	}
}
