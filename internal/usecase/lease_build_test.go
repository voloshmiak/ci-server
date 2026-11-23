package usecase_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestLeaseWithEmptyQueue(t *testing.T) {
	d := newDiamond(t)
	if got := d.lease(t, "w1", time.Now()); got != nil {
		t.Errorf("lease = %+v, want nil", got)
	}
}

func TestLeaseAssignsProjectAndDeps(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	first := d.lease(t, "w1", time.Now())
	d.finish(t, first, "w1", true)

	got := d.lease(t, "w1", time.Now())

	want := &usecase.Assignment{
		BuildID: got.BuildID,
		Project: pipeline.Source{Name: "api", RepoURL: "https://example.com/api.git", Branch: "main", Commit: "head-api"},
		Deps:    []pipeline.Source{{Name: "core", RepoURL: "https://example.com/core.git", Commit: "head-core"}},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("assignment mismatch (-want +got):\n%s", diff)
	}
}

func TestLeaseRespectsDependencies(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)

	core := d.lease(t, "w1", time.Now())
	if core.Project.Name != "core" {
		t.Fatalf("first lease = %q, want core", core.Project.Name)
	}
	if got := d.lease(t, "w2", time.Now()); got != nil {
		t.Fatalf("lease while core runs = %+v, want nil", got)
	}

	d.finish(t, core, "w1", true)
	var leased []string
	for range 2 {
		leased = append(leased, d.lease(t, "w2", time.Now()).Project.Name)
	}
	if diff := cmp.Diff([]string{"api", "web"}, leased); diff != "" {
		t.Errorf("leased after core mismatch (-want +got):\n%s", diff)
	}
	if got := d.lease(t, "w3", time.Now()); got != nil {
		t.Errorf("app leased before api and web finished: %+v", got)
	}
}

func TestLeasePublishesRunningEvent(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	d.tx.events.published = nil
	d.lease(t, "w1", time.Now())
	if got := len(d.tx.events.published); got != 1 {
		t.Errorf("published events = %d, want 1", got)
	}
}
