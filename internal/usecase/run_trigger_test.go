package usecase_test

import (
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
	d.trigger(t, d.core)
	d.heads.commits[d.core.RepoURL().String()] = "moved"
	d.heads.commits[d.app.RepoURL().String()] = "moved"

	if got := d.tx.builds.forProject(d.core.ID()).Commit(); got != "head-core" {
		t.Errorf("core build commit = %q, want head-core", got)
	}
	appBuild := d.tx.builds.forProject(d.app.ID())
	if got := appBuild.Commit(); got != "head-app" {
		t.Errorf("app build commit = %q, want head-app", got)
	}
	for _, dep := range appBuild.Deps() {
		if dep.Name == "core" && dep.Commit != "head-core" {
			t.Errorf("core dep commit = %q, want head-core", dep.Commit)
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
	_, err := usecase.NewTriggerRun(d.tx, d.heads, usecase.NewCoordinator()).Execute(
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
