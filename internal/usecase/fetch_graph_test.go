package usecase_test

import (
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/stats"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestFetchGraphFiltersByProduct(t *testing.T) {
	tx := newFakeTx()
	welcome, other := uuid.NewV7(), uuid.NewV7()
	core := tx.addProject(t, "core", &welcome)
	api := tx.addProject(t, "api", &welcome, core)
	stray := tx.addProject(t, "stray", &other, core)
	all, _ := tx.projects.All(t.Context())
	reader := &fakeReader{
		projects: all,
		statuses: map[uuid.UUID]build.Status{core.ID(): build.StatusSuccess},
	}

	view, err := usecase.NewFetchGraph(reader).Execute(t.Context(), &welcome)
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	var names []string
	for _, n := range view.Nodes {
		names = append(names, n.Name)
	}
	if diff := cmp.Diff([]string{"core", "api"}, names); diff != "" {
		t.Errorf("node names mismatch (-want +got):\n%s", diff)
	}
	wantEdges := []usecase.Edge{{From: core.ID(), To: api.ID()}}
	if diff := cmp.Diff(wantEdges, view.Edges); diff != "" {
		t.Errorf("edges mismatch (-want +got):\n%s", diff)
	}
	if view.Nodes[0].Status != build.StatusSuccess || view.Nodes[1].Status != "" {
		t.Errorf("statuses = %q, %q", view.Nodes[0].Status, view.Nodes[1].Status)
	}
	if view.Nodes[1].Weather != stats.WeatherNone {
		t.Errorf("weather of project without builds = %q, want none", view.Nodes[1].Weather)
	}

	everything, err := usecase.NewFetchGraph(reader).Execute(t.Context(), nil)
	if err != nil {
		t.Fatalf("Execute(nil) error: %v", err)
	}
	if len(everything.Nodes) != 3 || len(everything.Edges) != 2 {
		t.Errorf("unfiltered graph = %d nodes, %d edges; want 3, 2 (stray %s)", len(everything.Nodes), len(everything.Edges), stray.Name())
	}
}

func TestFetchGraphAddsWeatherFromStats(t *testing.T) {
	tx := newFakeTx()
	core := tx.addProject(t, "core", nil)
	all, _ := tx.projects.All(t.Context())
	reader := &fakeReader{
		projects:   all,
		standalone: []*stats.Project{{ID: core.ID(), Name: "core", Builds: statsBuilds("SSSSF")}},
	}
	view, err := usecase.NewFetchGraph(reader).Execute(t.Context(), nil)
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if got := view.Nodes[0]; got.Weather != stats.WeatherPartlyCloudy || got.SuccessRate != 0.8 {
		t.Errorf("node = weather %q rate %v, want partly-cloudy 0.8", got.Weather, got.SuccessRate)
	}
}
