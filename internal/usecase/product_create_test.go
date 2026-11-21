package usecase_test

import (
	"errors"
	"testing"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func TestCreateProductStoresProduct(t *testing.T) {
	tx := newFakeTx()
	view, err := usecase.NewCreateProduct(tx).Execute(t.Context(), usecase.NewProduct{Name: "welcome"})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	if view.Name != "welcome" {
		t.Errorf("view.Name = %q, want welcome", view.Name)
	}
	if _, ok := tx.products.byID[view.ID]; !ok {
		t.Error("product was not stored")
	}
}

func TestCreateProductValidates(t *testing.T) {
	_, err := usecase.NewCreateProduct(newFakeTx()).Execute(t.Context(), usecase.NewProduct{Name: "Bad Name"})
	if !errors.Is(err, project.ErrValidation) {
		t.Errorf("Execute() error = %v, want %v", err, project.ErrValidation)
	}
	if fe, ok := errors.AsType[*usecase.FieldError](err); !ok || fe.Field != usecase.FieldName {
		t.Errorf("Execute() error = %v, want FieldError for %v", err, usecase.FieldName)
	}
}

func TestCreateProductNameTaken(t *testing.T) {
	uc := usecase.NewCreateProduct(newFakeTx())
	if _, err := uc.Execute(t.Context(), usecase.NewProduct{Name: "welcome"}); err != nil {
		t.Fatalf("first Execute() error: %v", err)
	}
	_, err := uc.Execute(t.Context(), usecase.NewProduct{Name: "welcome"})
	if !errors.Is(err, project.ErrNameTaken) {
		t.Errorf("Execute() error = %v, want %v", err, project.ErrNameTaken)
	}
}
