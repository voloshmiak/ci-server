package usecase

import (
	"context"

	"github.com/voloshmiak/ci-server/internal/project"
)

type CreateProduct struct {
	tx TransactionProvider
}

func NewCreateProduct(tx TransactionProvider) *CreateProduct {
	return &CreateProduct{tx: tx}
}

type NewProduct struct {
	Name string
}

func (c *CreateProduct) Execute(ctx context.Context, in NewProduct) (ProductView, error) {
	name, err := project.NewName(in.Name)
	if err != nil {
		return ProductView{}, &FieldError{Field: FieldName, Err: err}
	}
	product := project.NewProduct(name)
	err = c.tx.Transact(ctx, func(a Adapters) error {
		return a.Products.Add(ctx, product)
	})
	if err != nil {
		return ProductView{}, err
	}
	return ProductView{ID: product.ID(), Name: product.Name().String()}, nil
}
