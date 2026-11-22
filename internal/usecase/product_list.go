package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

type productReader interface {
	AllProducts(context.Context) ([]*project.Product, error)
	statsReader
}

type ListProducts struct {
	reader productReader
}

func NewListProducts(reader productReader) *ListProducts {
	return &ListProducts{reader: reader}
}

func (l *ListProducts) Execute(ctx context.Context) ([]ProductView, error) {
	products, err := l.reader.AllProducts(ctx)
	if err != nil {
		return nil, err
	}
	tree, _, err := l.reader.Tree(ctx)
	if err != nil {
		return nil, err
	}
	statuses := make(map[uuid.UUID]build.Status, len(tree))
	for _, p := range tree {
		statuses[p.ID] = productSummary(p).Status
	}
	views := make([]ProductView, 0, len(products))
	for _, p := range products {
		views = append(views, ProductView{ID: p.ID(), Name: p.Name().String(), Status: statuses[p.ID()]})
	}
	return views, nil
}
