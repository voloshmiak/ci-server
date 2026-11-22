package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/stats"
)

type FetchStats struct {
	reader statsReader
}

func NewFetchStats(reader statsReader) *FetchStats {
	return &FetchStats{reader: reader}
}

func (f *FetchStats) Execute(ctx context.Context) (StatsView, error) {
	products, projects, err := f.reader.Tree(ctx)
	if err != nil {
		return StatsView{}, err
	}
	var counter stats.Counter
	for _, product := range products {
		product.Accept(&counter)
	}
	for _, p := range projects {
		p.Accept(&counter)
	}
	view := StatsView{
		Success:      counter.Success,
		Failed:       counter.Failed,
		Rate:         counter.Rate(),
		MeanDuration: counter.MeanDuration(),
		Products:     make([]ProductView, 0, len(products)),
		Projects:     []ProjectView{},
	}
	for _, product := range products {
		view.Products = append(view.Products, productSummary(product))
	}
	standing := standings(products, projects)
	for _, product := range products {
		for _, p := range product.Projects {
			view.Projects = append(view.Projects, statsProjectView(p, standing))
		}
	}
	for _, p := range projects {
		view.Projects = append(view.Projects, statsProjectView(p, standing))
	}
	return view, nil
}

func statsProjectView(p *stats.Project, standing map[uuid.UUID]projectStanding) ProjectView {
	s := standing[p.ID]
	return ProjectView{
		ID:           p.ID,
		Name:         p.Name,
		Weather:      s.weather,
		SuccessRate:  s.rate,
		Success:      s.success,
		Failed:       s.failed,
		MeanDuration: s.meanDuration,
	}
}
