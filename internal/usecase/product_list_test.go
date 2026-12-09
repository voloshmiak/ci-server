package usecase_test

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestListProducts(t *testing.T) {
	welcome := project.NewProduct(project.RestoreName("welcome"))
	reader := &fakeReader{products: []*project.Product{welcome}}
	got, err := usecase.NewListProducts(reader).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	want := []usecase.ProductView{{ID: welcome.ID(), Name: "welcome"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("views mismatch (-want +got):\n%s", diff)
	}
}

func TestListProductsSummaryStatus(t *testing.T) {
	shop := project.NewProduct(project.RestoreName("shop"))
	blog := project.NewProduct(project.RestoreName("blog"))
	idle := project.NewProduct(project.RestoreName("idle"))
	reader := &fakeReader{
		products: []*project.Product{blog, idle, shop},
		statsTree: []*stats.Product{
			{ID: shop.ID(), Name: "shop", Projects: []*stats.Project{
				{Name: "api", Builds: statsBuilds("FS")},
				{Name: "web", Builds: []*stats.Build{{Status: build.StatusRunning}}},
			}},
			{ID: blog.ID(), Name: "blog", Projects: []*stats.Project{
				{Name: "site", Builds: []*stats.Build{{Status: build.StatusSkipped}, {Status: build.StatusSuccess, Duration: time.Second}}},
			}},
			{ID: idle.ID(), Name: "idle", Projects: []*stats.Project{{Name: "empty"}}},
		},
	}
	got, err := usecase.NewListProducts(reader).Execute(t.Context())
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	want := []usecase.ProductView{
		{ID: blog.ID(), Name: "blog", Status: build.StatusSuccess},
		{ID: idle.ID(), Name: "idle"},
		{ID: shop.ID(), Name: "shop", Status: build.StatusFailed},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("views mismatch (-want +got):\n%s", diff)
	}
}
