package usecase

import (
	"context"

	"github.com/voloshmiak/ci-server/internal/project"
)

type productLister interface {
	AllProducts(context.Context) ([]*project.Product, error)
}

type ListProducts struct {
	reader productLister
}

func NewListProducts(reader productLister) *ListProducts {
	return &ListProducts{reader: reader}
}

func (l *ListProducts) Execute(ctx context.Context) ([]ProductView, error) {
	products, err := l.reader.AllProducts(ctx)
	if err != nil {
		return nil, err
	}
	views := make([]ProductView, 0, len(products))
	for _, p := range products {
		views = append(views, ProductView{ID: p.ID(), Name: p.Name().String()})
	}
	return views, nil
}
