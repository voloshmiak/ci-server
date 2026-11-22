package usecase_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/project"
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
