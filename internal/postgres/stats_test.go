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

func TestStatsTreeProductHealth(t *testing.T) {
	db := testDB(t)
	core, api := addShopFixtures(t, db)
	advance := func(p *project.Project, finish func(*build.Build, time.Time) error) { advanceBuild(t, db, p, finish) }
	succeed := func(b *build.Build, at time.Time) error { return b.Finish("w", true, "", at) }
	fail := func(b *build.Build, at time.Time) error { return b.Finish("w", false, "", at) }
	keepRunning := func(*build.Build, time.Time) error { return nil }

	tests := []struct {
		name  string
		step  func()
		want  build.Status
		count [2]int
	}{
		{name: "no builds", step: func() {}, want: "", count: [2]int{0, 0}},
		{name: "first success", step: func() { advance(core, succeed) }, want: build.StatusSuccess, count: [2]int{1, 0}},
		{name: "running", step: func() { advance(api, keepRunning) }, want: build.StatusRunning, count: [2]int{1, 0}},
		{name: "latest failed", step: func() { advance(core, fail) }, want: build.StatusFailed, count: [2]int{1, 1}},
		{name: "recovered", step: func() { advance(core, succeed) }, want: build.StatusRunning, count: [2]int{2, 1}},
	}
	for _, tt := range tests {
		tt.step()
		products, _, err := NewStatsTree(db).Tree(t.Context())
		if err != nil {
			t.Fatalf("%s: Tree() error: %v", tt.name, err)
		}
		got := make(map[string]*stats.Product, len(products))
		for _, p := range products {
			got[p.Name] = p
		}
		var health, idleHealth stats.Health
		var counter stats.Counter
		got["shop"].Accept(&health)
		got["shop"].Accept(&counter)
		got["idle"].Accept(&idleHealth)
		if health.Status() != tt.want || idleHealth.Status() != "" {
			t.Errorf("%s: shop = %q idle = %q, want %q and none", tt.name, health.Status(), idleHealth.Status(), tt.want)
		}
		if counter.Success != tt.count[0] || counter.Failed != tt.count[1] {
			t.Errorf("%s: counter = %+v, want %v", tt.name, counter, tt.count)
		}
	}
}

func advanceBuild(t *testing.T, db *Database, p *project.Project, finish func(*build.Build, time.Time) error) {
	t.Helper()
	b := addSingleBuild(t, db, p)
	started := time.Now().UTC()
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		_, err := a.Builds.UpdateByID(t.Context(), b.ID(), func(b *build.Build) error {
			if err := b.Start("w", started); err != nil {
				return err
			}
			return finish(b, started.Add(time.Second))
		})
		return err
	})
	if err != nil {
		t.Fatalf("advance build: %v", err)
	}
}

func addShopFixtures(t *testing.T, db *Database) (*project.Project, *project.Project) {
	t.Helper()
	shop := newTestProduct(t, "shop")
	idle := newTestProduct(t, "idle")
	inShop := func(name string) *project.Project {
		n, _ := project.NewName(name)
		repo, _ := project.NewRepoURL("https://example.com/" + name + ".git")
		branch, _ := project.NewBranch("main")
		return project.New(n, repo, branch, new(shop.ID()))
	}
	core, api := inShop("core"), inShop("api")
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		for _, p := range []*project.Product{shop, idle} {
			if err := a.Products.Add(t.Context(), p); err != nil {
				return err
			}
		}
		if err := a.Projects.Add(t.Context(), core); err != nil {
			return err
		}
		return a.Projects.Add(t.Context(), api)
	})
	if err != nil {
		t.Fatalf("add fixtures: %v", err)
	}
	return core, api
}
