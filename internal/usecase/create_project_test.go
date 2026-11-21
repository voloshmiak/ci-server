package usecase_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestCreateProjectDefaultsBranch(t *testing.T) {
	tx := newFakeTx()
	view, err := usecase.NewCreateProject(tx).Execute(t.Context(), usecase.NewProject{
		Name:    "core",
		RepoURL: "https://example.com/core.git",
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	want := usecase.ProjectView{
		ID:      view.ID,
		Name:    "core",
		RepoURL: "https://example.com/core.git",
		Branch:  "main",
		Weather: stats.WeatherNone,
	}
	if diff := cmp.Diff(want, view); diff != "" {
		t.Errorf("Execute() view mismatch (-want +got):\n%s", diff)
	}
	if _, ok := tx.projects.byID[view.ID]; !ok {
		t.Error("project was not stored")
	}
}

func TestCreateProjectValidates(t *testing.T) {
	valid := usecase.NewProject{Name: "core", RepoURL: "https://example.com/core.git", Branch: "main"}
	tests := []struct {
		name   string
		mutate func(*usecase.NewProject)
		field  usecase.Field
	}{
		{"name", func(p *usecase.NewProject) { p.Name = "Bad Name" }, usecase.FieldName},
		{"empty name", func(p *usecase.NewProject) { p.Name = "" }, usecase.FieldName},
		{"repo url", func(p *usecase.NewProject) { p.RepoURL = "ftp://x" }, usecase.FieldRepoURL},
		{"branch", func(p *usecase.NewProject) { p.Branch = "a b" }, usecase.FieldBranch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := newFakeTx()
			in := valid
			tt.mutate(&in)
			_, err := usecase.NewCreateProject(tx).Execute(t.Context(), in)
			if !errors.Is(err, project.ErrValidation) {
				t.Errorf("Execute() error = %v, want %v", err, project.ErrValidation)
			}
			if fe, ok := errors.AsType[*usecase.FieldError](err); !ok || fe.Field != tt.field {
				t.Errorf("Execute() error = %v, want FieldError for %v", err, tt.field)
			}
			if tx.calls != 0 {
				t.Errorf("transactions = %d, want 0", tx.calls)
			}
		})
	}
}

func TestCreateProjectNameTaken(t *testing.T) {
	tx := newFakeTx()
	tx.addProject(t, "core", nil)
	_, err := usecase.NewCreateProject(tx).Execute(t.Context(), usecase.NewProject{
		Name:    "core",
		RepoURL: "https://example.com/other.git",
	})
	if !errors.Is(err, project.ErrNameTaken) {
		t.Errorf("Execute() error = %v, want %v", err, project.ErrNameTaken)
	}
	if len(tx.projects.byID) != 1 {
		t.Errorf("stored projects = %d, want 1", len(tx.projects.byID))
	}
}

func TestCreateProjectUnknownProduct(t *testing.T) {
	tx := newFakeTx()
	missing := uuid.NewV7()
	_, err := usecase.NewCreateProject(tx).Execute(t.Context(), usecase.NewProject{
		Name:      "core",
		RepoURL:   "https://example.com/core.git",
		ProductID: &missing,
	})
	if !errors.Is(err, project.ErrNotFound) {
		t.Errorf("Execute() error = %v, want %v", err, project.ErrNotFound)
	}
	if len(tx.projects.byID) != 0 {
		t.Errorf("stored projects = %d, want 0", len(tx.projects.byID))
	}
}

func TestCreateProjectInProduct(t *testing.T) {
	tx := newFakeTx()
	product, err := usecase.NewCreateProduct(tx).Execute(t.Context(), usecase.NewProduct{Name: "welcome"})
	if err != nil {
		t.Fatalf("CreateProduct error: %v", err)
	}
	view, err := usecase.NewCreateProject(tx).Execute(t.Context(), usecase.NewProject{
		Name:      "core",
		RepoURL:   "https://example.com/core.git",
		ProductID: &product.ID,
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if view.ProductID == nil || *view.ProductID != product.ID {
		t.Errorf("view.ProductID = %v, want %v", view.ProductID, product.ID)
	}
}
