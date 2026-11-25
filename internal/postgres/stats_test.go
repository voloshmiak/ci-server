package postgres

import (
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestStatsTreeNewestFirst(t *testing.T) {
	db := testDB(t)
	product := newTestProduct(t, "welcome")
	name, _ := project.NewName("core")
	repo, _ := project.NewRepoURL("https://example.com/core.git")
	branch, _ := project.NewBranch("main")
	inProduct := project.New(name, repo, branch, new(product.ID()))
	standalone := newTestProject(t, "solo")
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		if err := a.Products.Add(t.Context(), product); err != nil {
			return err
		}
		if err := a.Projects.Add(t.Context(), inProduct); err != nil {
			return err
		}
		return a.Projects.Add(t.Context(), standalone)
	})
	if err != nil {
		t.Fatalf("add fixtures: %v", err)
	}
	finish := func(p *project.Project, success bool, took time.Duration) {
		b := addSingleBuild(t, db, p)
		started := time.Now().UTC()
		err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
			_, err := a.Builds.UpdateByID(t.Context(), b.ID(), func(b *build.Build) error {
				if err := b.Start("w", started); err != nil {
					return err
				}
				return b.Finish("w", success, "", started.Add(took))
			})
			return err
		})
		if err != nil {
			t.Fatalf("finish build: %v", err)
		}
	}
	finish(inProduct, true, 2*time.Second)
	finish(inProduct, false, 4*time.Second)
	finish(standalone, true, time.Second)

	products, projects, err := NewStatsTree(db).Tree(t.Context())
	if err != nil {
		t.Fatalf("Tree() error: %v", err)
	}

	want := []*stats.Product{{ID: product.ID(), Name: "welcome", Projects: []*stats.Project{{
		ID: inProduct.ID(), Name: "core", Builds: []*stats.Build{
			{Status: build.StatusFailed, Duration: 4 * time.Second},
			{Status: build.StatusSuccess, Duration: 2 * time.Second},
		},
	}}}}
	if diff := cmp.Diff(want, products, cmpopts.EquateApproxTime(time.Millisecond), cmpopts.EquateComparable(), cmp.Comparer(func(a, b time.Duration) bool { return (a - b).Abs() < time.Millisecond })); diff != "" {
		t.Errorf("products mismatch (-want +got):\n%s", diff)
	}
	if len(projects) != 1 || projects[0].Name != "solo" || len(projects[0].Builds) != 1 {
		t.Errorf("standalone projects = %+v, want solo with one build", projects)
	}
}
