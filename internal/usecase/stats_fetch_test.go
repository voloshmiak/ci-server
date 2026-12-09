package usecase_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/stats"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestFetchStatsUsesVisitors(t *testing.T) {
	stable, flaky, loose, welcome := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	reader := &fakeReader{
		statsTree: []*stats.Product{{ID: welcome, Name: "welcome", Projects: []*stats.Project{
			{ID: stable, Name: "core", Builds: statsBuilds("SSSSS")},
			{ID: flaky, Name: "api", Builds: statsBuilds("SFFFF")},
		}}},
		standalone: []*stats.Project{{ID: loose, Name: "tool"}},
	}
	view, err := usecase.NewFetchStats(reader).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if view.Success != 6 || view.Failed != 4 || view.Rate != 0.6 || view.MeanDuration != 10*time.Second {
		t.Errorf("totals = %d/%d rate %v mean %v", view.Success, view.Failed, view.Rate, view.MeanDuration)
	}
	wantProducts := []usecase.ProductView{
		{ID: welcome, Name: "welcome", Status: build.StatusSuccess, SuccessRate: 0.6, Success: 6, Failed: 4, MeanDuration: 10 * time.Second},
	}
	if diff := cmp.Diff(wantProducts, view.Products); diff != "" {
		t.Errorf("products mismatch (-want +got):\n%s", diff)
	}
	want := []usecase.ProjectView{
		{ID: stable, Name: "core", Weather: stats.WeatherSunny, SuccessRate: 1, Success: 5, MeanDuration: 10 * time.Second},
		{ID: flaky, Name: "api", Weather: stats.WeatherStorm, SuccessRate: 0.2, Success: 1, Failed: 4, MeanDuration: 10 * time.Second},
		{ID: loose, Name: "tool", Weather: stats.WeatherNone},
	}
	if diff := cmp.Diff(want, view.Projects); diff != "" {
		t.Errorf("projects mismatch (-want +got):\n%s", diff)
	}
}
