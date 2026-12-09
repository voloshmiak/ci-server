package usecase_test

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestCoordinatorSkipsTransitiveDependents(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	d.tx.events.published = nil
	now := time.Now().UTC()
	coreBuild := d.tx.builds.forProject(d.core.ID())
	started, err := d.tx.builds.UpdateByID(t.Context(), coreBuild.ID(), func(b *build.Build) error {
		return b.Start("w1", now)
	})
	if err != nil {
		t.Fatalf("Start() error: %v", err)
	}
	failed, err := d.tx.builds.UpdateByID(t.Context(), started.ID(), func(b *build.Build) error {
		return b.Finish("w1", false, "boom", now)
	})
	if err != nil {
		t.Fatalf("Finish() error: %v", err)
	}

	if err = usecase.NewCoordinator().Handle(t.Context(), d.tx.adapters(), failed.Events()); err != nil {
		t.Fatalf("Handle() error: %v", err)
	}

	for _, name := range []string{"api", "web", "app"} {
		var b *build.Build
		for _, candidate := range d.tx.builds.all() {
			if candidate.ProjectName() == name {
				b = candidate
			}
		}
		if b == nil {
			t.Fatalf("no build for %s", name)
		}
		if b.Status() != build.StatusSkipped {
			t.Errorf("%s status = %q, want skipped", name, b.Status())
		}
		if want := "dependency core did not succeed"; b.Reason() != want {
			t.Errorf("%s reason = %q, want %q", name, b.Reason(), want)
		}
	}
	if got := len(d.tx.events.published); got != 4 {
		t.Errorf("published events = %d, want 4", got)
	}
}

func TestCoordinatorIgnoresSuccess(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	d.tx.events.published = nil
	now := time.Now().UTC()
	coreBuild := d.tx.builds.forProject(d.core.ID())
	updated, err := d.tx.builds.UpdateByID(t.Context(), coreBuild.ID(), func(b *build.Build) error {
		if err := b.Start("w1", now); err != nil {
			return err
		}
		return b.Finish("w1", true, "", now)
	})
	if err != nil {
		t.Fatalf("UpdateByID() error: %v", err)
	}

	if err = usecase.NewCoordinator().Handle(t.Context(), d.tx.adapters(), updated.Events()); err != nil {
		t.Fatalf("Handle() error: %v", err)
	}

	var statuses []build.Status
	for _, b := range d.tx.builds.all() {
		statuses = append(statuses, b.Status())
	}
	want := []build.Status{build.StatusSuccess, build.StatusQueued, build.StatusQueued, build.StatusQueued}
	if diff := cmp.Diff(want, statuses); diff != "" {
		t.Errorf("statuses mismatch (-want +got):\n%s", diff)
	}
	if got := len(d.tx.events.published); got != 2 {
		t.Errorf("published events = %d, want 2", got)
	}
}

func TestCoordinatorToleratesAlreadyFinishedDependents(t *testing.T) {
	d := newDiamond(t)
	d.trigger(t, d.core)
	d.tx.events.published = nil
	now := time.Now().UTC()
	coreBuild := d.tx.builds.forProject(d.core.ID())
	failed, err := d.tx.builds.UpdateByID(t.Context(), coreBuild.ID(), func(b *build.Build) error {
		if err := b.Start("w1", now); err != nil {
			return err
		}
		return b.Finish("w1", false, "boom", now)
	})
	if err != nil {
		t.Fatalf("UpdateByID() error: %v", err)
	}
	apiBuild := d.tx.builds.forProject(d.api.ID())
	if _, err = d.tx.builds.UpdateByID(t.Context(), apiBuild.ID(), func(b *build.Build) error {
		return b.Skip("concurrent", now)
	}); err != nil {
		t.Fatalf("Skip() error: %v", err)
	}
	a := d.tx.adapters()
	a.Builds = staleQueue{fakeBuilds: d.tx.builds, stale: apiBuild}
	if err = usecase.NewCoordinator().Handle(t.Context(), a, failed.Events()); err != nil {
		t.Fatalf("Handle() error: %v", err)
	}

	if got := d.tx.builds.forProject(d.api.ID()).Reason(); got != "concurrent" {
		t.Errorf("api reason = %q, want untouched concurrent", got)
	}
	if got := d.tx.builds.forProject(d.app.ID()).Status(); got != build.StatusSkipped {
		t.Errorf("app status = %q, want skipped", got)
	}
}

type staleQueue struct {
	*fakeBuilds
	stale *build.Build
}

func (s staleQueue) QueuedInRun(ctx context.Context, runID uuid.UUID) ([]*build.Build, error) {
	queued, err := s.fakeBuilds.QueuedInRun(ctx, runID)
	return append(queued, s.stale), err
}
