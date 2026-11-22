package usecase_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestFetchProjectWithoutBuilds(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	reader := &fakeReader{}
	view, builds, err := usecase.NewFetchProject(tx.projects, reader).Execute(t.Context(), core.ID())
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if view.Status != "" || view.Weather != stats.WeatherNone {
		t.Errorf("status %q weather %q, want empty and none", view.Status, view.Weather)
	}
	if len(builds) != 0 {
		t.Errorf("builds = %d, want 0", len(builds))
	}
}

func TestFetchProjectReturnsRecentBuildsWithSteps(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	b := newBuild(t, core)
	steps := []build.Step{{Name: "test", Status: "success", StartedAt: time.Unix(1, 0).UTC(), Duration: time.Second}}
	reader := &fakeReader{
		builds:     []*build.Build{b},
		steps:      map[uuid.UUID][]build.Step{b.ID(): steps},
		causes:     map[uuid.UUID]string{b.RunID(): "poll"},
		statuses:   map[uuid.UUID]build.Status{core.ID(): build.StatusQueued},
		standalone: []*stats.Project{{ID: core.ID(), Name: "core", Builds: statsBuilds("SSSS")}},
	}
	view, builds, err := usecase.NewFetchProject(tx.projects, reader).Execute(t.Context(), core.ID())
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if view.Status != build.StatusQueued || view.Weather != stats.WeatherSunny || view.SuccessRate != 1 {
		t.Errorf("view = %+v", view)
	}
	if view.Success != 4 || view.Failed != 0 || view.MeanDuration != 10*time.Second {
		t.Errorf("counts = %d/%d mean %v, want 4/0 mean 10s", view.Success, view.Failed, view.MeanDuration)
	}
	if builds[0].Cause != "poll" {
		t.Errorf("build cause = %q, want poll", builds[0].Cause)
	}
	if len(builds) != 1 || builds[0].ID != b.ID() || builds[0].Commit != "abc123" {
		t.Fatalf("builds = %+v", builds)
	}
	if diff := cmp.Diff(steps, builds[0].Steps); diff != "" {
		t.Errorf("steps mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]int{50}, reader.limits); diff != "" {
		t.Errorf("limits mismatch (-want +got):\n%s", diff)
	}
}

func TestFetchProjectNotFound(t *testing.T) {
	tx := newFakeTx()
	_, _, err := usecase.NewFetchProject(tx.projects, &fakeReader{}).Execute(t.Context(), uuid.NewV7())
	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("Execute() error = %v, want %v", err, project.ErrNotFound)
	}
}
