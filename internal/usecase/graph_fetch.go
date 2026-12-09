package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
)

type projectLister interface {
	All(context.Context) ([]*project.Project, error)
}

type statusReader interface {
	LatestByProject(context.Context) (map[uuid.UUID]build.Status, error)
}

type statsReader interface {
	Tree(context.Context) ([]*stats.Product, []*stats.Project, error)
}

type graphReader interface {
	projectLister
	statusReader
	statsReader
}

type FetchGraph struct {
	reader graphReader
}

func NewFetchGraph(reader graphReader) *FetchGraph {
	return &FetchGraph{reader: reader}
}

func (f *FetchGraph) Execute(ctx context.Context, productID *uuid.UUID) (GraphView, error) {
	projects, err := f.reader.All(ctx)
	if err != nil {
		return GraphView{}, err
	}
	statuses, err := f.reader.LatestByProject(ctx)
	if err != nil {
		return GraphView{}, err
	}
	products, standalone, err := f.reader.Tree(ctx)
	if err != nil {
		return GraphView{}, err
	}
	standing := standings(products, standalone)

	graph := project.NewGraph(projects)
	included := make(map[uuid.UUID]*project.Project, len(projects))
	for _, p := range projects {
		if productID == nil || (p.ProductID() != nil && *p.ProductID() == *productID) {
			included[p.ID()] = p
		}
	}

	view := GraphView{Nodes: []ProjectView{}, Edges: []Edge{}}
	for _, id := range graph.Order() {
		p, ok := included[id]
		if !ok {
			continue
		}
		view.Nodes = append(view.Nodes, toProjectView(p, statuses[id], standing[id]))
		for _, dep := range p.DependsOn() {
			if _, ok := included[dep]; ok {
				view.Edges = append(view.Edges, Edge{From: dep, To: id})
			}
		}
	}
	return view, nil
}
