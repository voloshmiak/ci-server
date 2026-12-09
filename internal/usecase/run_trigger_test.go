package usecase_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestTriggerPinsCommits(t *testing.T) {
	d := newDiamond(t)
	d.heads.sequence = true
	d.trigger(t, d.core)

	counts := map[string]int{}
	for _, url := range d.heads.calls {
		counts[url]++
	}
	for url, n := range counts {
		if n != 1 {
			t.Errorf("Head(%s) called %d times, want 1", url, n)
		}
	}
	if len(counts) != 4 {
		t.Errorf("Head called for %d repositories, want 4", len(counts))
	}
	own := map[string]string{}
	for _, b := range d.tx.builds.all() {
		own[b.ProjectName()] = b.Commit()
	}
	for _, b := range d.tx.builds.all() {
		for _, dep := range b.Deps() {
			if dep.Commit != own[dep.Name] {
				t.Errorf("%s dep %s commit = %q, want %q", b.ProjectName(), dep.Name, dep.Commit, own[dep.Name])
			}
		}
	}
}

func TestTriggerRecordsLastSeenCommit(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)

	for _, p := range []*project.Project{d.core, d.api, d.web, d.app} {
		got, err := d.tx.projects.ByID(t.Context(), p.ID())
		if err != nil {
			t.Fatalf("ByID() error: %v", err)
		}
		if want := "head-" + p.Name().String(); got.LastSeenCommit() != want {
			t.Errorf("%s LastSeenCommit = %q, want %q", p.Name(), got.LastSeenCommit(), want)
		}
	}
}

func TestTriggerWithUnreachableRepoQueuesBuild(t *testing.T) {
	d := newDiamond(t)
	d.heads.errs = map[string]error{d.core.RepoURL().String(): errors.New("unreachable")}

	runID := d.trigger(t, d.core)

	coreBuild := d.tx.builds.forProject(d.core.ID())
	if coreBuild == nil || coreBuild.Commit() != "" || coreBuild.Status() != build.StatusQueued {
		t.Fatalf("core build = %+v, want queued with empty commit", coreBuild)
	}
	if coreBuild.RunID() != runID {
		t.Errorf("core build run = %v, want %v", coreBuild.RunID(), runID)
	}
	got, _ := d.tx.projects.ByID(t.Context(), d.core.ID())
	if got.LastSeenCommit() != "" {
		t.Errorf("core LastSeenCommit = %q, want empty", got.LastSeenCommit())
	}
}

func TestTriggerDepsAreTransitive(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)

	var got []string
	for _, dep := range d.tx.builds.forProject(d.app.ID()).Deps() {
		got = append(got, dep.Name)
	}
	if diff := cmp.Diff([]string{"core", "api", "web"}, got); diff != "" {
		t.Errorf("app deps mismatch (-want +got):\n%s", diff)
	}
}

func TestTriggerPlansDownstreamAndStaleUpstream(t *testing.T) {
	d := newDiamond(t)
	d.tx.builds.store(succeededBuild(t, d.core, "head-core"))

	d.trigger(t, d.api)

	if d.tx.builds.forProject(d.core.ID()).Status() != build.StatusSuccess {
		t.Error("up-to-date upstream core must not be queued again")
	}
	for _, p := range []*project.Project{d.api, d.app} {
		if d.tx.builds.forProject(p.ID()).Status() != build.StatusQueued {
			t.Errorf("%s build was not queued", p.Name())
		}
	}
	if d.tx.builds.forProject(d.web.ID()) != nil {
		t.Error("web is not downstream of api and must not be built")
	}
}

func TestTriggerUnknownProject(t *testing.T) {
	d := newDiamond(t)
	_, err := usecase.NewTriggerRun(d.tx, d.tx.projects, d.heads, usecase.NewCoordinator()).Execute(
		t.Context(), usecase.RunRequest{ProjectID: uuid.NewV7(), Cause: build.CauseManual})
	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("Execute() error = %v, want project.ErrNotFound", err)
	}
}

func succeededBuild(t *testing.T, p *project.Project, commit string) *build.Build {
	t.Helper()
	b := build.New(uuid.NewV7(), p.ID(), p.Name().String(), p.RepoURL().String(), "main", commit, nil)
	now := b.QueuedAt()
	if err := b.Start("w1", now); err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	if err := b.Finish("w1", true, "", now); err != nil {
		t.Fatalf("Finish() error: %v", err)
	}
	return b
}

func TestTriggerPublishesQueuedEvents(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)

	if got := len(d.tx.events.published); got != 4 {
		t.Fatalf("published events = %d, want 4", got)
	}
	for _, e := range d.tx.events.published {
		if sc, ok := e.(build.StatusChanged); !ok || sc.Status != build.StatusQueued {
			t.Errorf("event = %+v, want queued StatusChanged", e)
		}
	}
}

type transactionAwareHeads struct {
	tx           *fakeTx
	inside       *fakeHeads
	calledInside int
}

func (h *transactionAwareHeads) Head(ctx context.Context, repoURL, branch string) (string, error) {
	if h.tx.inside {
		h.calledInside++
	}
	return h.inside.Head(ctx, repoURL, branch)
}

func TestTriggerResolvesHeadsOutsideTransaction(t *testing.T) {
	d := newDiamond(t)
	heads := &transactionAwareHeads{tx: d.tx, inside: d.heads}

	_, err := usecase.NewTriggerRun(d.tx, d.tx.projects, heads, usecase.NewCoordinator()).Execute(
		t.Context(), usecase.RunRequest{ProjectID: d.core.ID(), Cause: build.CauseManual})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	if heads.calledInside != 0 {
		t.Errorf("Head called %d times inside the transaction, want 0", heads.calledInside)
	}
	if len(d.heads.calls) != 4 {
		t.Errorf("Head called %d times, want 4", len(d.heads.calls))
	}
}

func TestTriggerSkipsProjectsWithActiveBuild(t *testing.T) {
	d := newDiamond(t)
	d.tx.builds.active = map[uuid.UUID]bool{d.api.ID(): true}

	d.trigger(t, d.core)

	if d.tx.builds.forProject(d.api.ID()) != nil {
		t.Error("api has an active build and must not be queued again")
	}
	for _, p := range []*project.Project{d.core, d.web, d.app} {
		if d.tx.builds.forProject(p.ID()) == nil {
			t.Errorf("%s build was not queued", p.Name())
		}
	}
	got, _ := d.tx.projects.ByID(t.Context(), d.api.ID())
	if got.LastSeenCommit() != "" {
		t.Errorf("api LastSeenCommit = %q, want unchanged empty", got.LastSeenCommit())
	}
}

func TestTriggerReportsAlreadyActive(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	tx.builds.active = map[uuid.UUID]bool{core.ID(): true}
	heads := &fakeHeads{commits: map[string]string{core.RepoURL().String(): "c1"}}

	_, err := usecase.NewTriggerRun(tx, tx.projects, heads, usecase.NewCoordinator()).Execute(
		t.Context(), usecase.RunRequest{ProjectID: core.ID(), Cause: build.CauseManual})

	if !errors.Is(err, usecase.ErrAlreadyActive) {
		t.Errorf("Execute() error = %v, want usecase.ErrAlreadyActive", err)
	}
	if len(tx.builds.runs) != 0 {
		t.Errorf("runs = %d, want 0", len(tx.builds.runs))
	}
}
