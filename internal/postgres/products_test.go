package postgres

import (
	"errors"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

func newTestProduct(t *testing.T, name string) *project.Product {
	t.Helper()
	n, err := project.NewName(name)
	if err != nil {
		t.Fatalf("NewName(%q) error: %v", name, err)
	}
	return project.NewProduct(n)
}

func TestProductsRoundTrip(t *testing.T) {
	db := testDB(t)
	want := newTestProduct(t, "welcome")
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		return a.Products.Add(t.Context(), want)
	})
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	byID, err := NewProducts(db).ByID(t.Context(), want.ID())
	if err != nil {
		t.Fatalf("ByID() error: %v", err)
	}
	name, _ := project.NewName("welcome")
	var byName *project.Product
	err = NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		var err error
		byName, err = a.Products.ByName(t.Context(), name)
		return err
	})
	if err != nil {
		t.Fatalf("ByName() error: %v", err)
	}

	for label, got := range map[string]*project.Product{"ByID": byID, "ByName": byName} {
		if diff := cmp.Diff(want.Snapshot(), got.Snapshot(), snapshotOptions...); diff != "" {
			t.Errorf("%s snapshot mismatch (-want +got):\n%s", label, diff)
		}
	}
}

func TestProductDuplicateNameIsNameTaken(t *testing.T) {
	db := testDB(t)
	provider := NewTransactionProvider(db)
	err := provider.Transact(t.Context(), func(a usecase.Adapters) error {
		return a.Products.Add(t.Context(), newTestProduct(t, "welcome"))
	})
	if err != nil {
		t.Fatalf("first Add() error: %v", err)
	}

	err = provider.Transact(t.Context(), func(a usecase.Adapters) error {
		return a.Products.Add(t.Context(), newTestProduct(t, "welcome"))
	})

	if !errors.Is(err, project.ErrNameTaken) {
		t.Errorf("Add() error = %v, want %v", err, project.ErrNameTaken)
	}
}

func TestProductNotFound(t *testing.T) {
	db := testDB(t)
	name, _ := project.NewName("missing")

	_, byIDErr := NewProducts(db).ByID(t.Context(), uuid.NewV7())
	byNameErr := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		_, err := a.Products.ByName(t.Context(), name)
		return err
	})

	if !errors.Is(byIDErr, project.ErrNotFound) {
		t.Errorf("ByID() error = %v, want %v", byIDErr, project.ErrNotFound)
	}
	if !errors.Is(byNameErr, project.ErrNotFound) {
		t.Errorf("ByName() error = %v, want %v", byNameErr, project.ErrNotFound)
	}
}

func TestAllProductsOrderedByName(t *testing.T) {
	db := testDB(t)
	err := NewTransactionProvider(db).Transact(t.Context(), func(a usecase.Adapters) error {
		for _, name := range []string{"zeta", "alpha"} {
			if err := a.Products.Add(t.Context(), newTestProduct(t, name)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Add() error: %v", err)
	}

	got, err := NewProducts(db).AllProducts(t.Context())
	if err != nil {
		t.Fatalf("AllProducts() error: %v", err)
	}

	if len(got) != 2 || got[0].Name().String() != "alpha" || got[1].Name().String() != "zeta" {
		t.Errorf("AllProducts() = %v, want [alpha zeta]", got)
	}
}
