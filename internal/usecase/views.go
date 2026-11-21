package usecase

import (
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/stats"
)

type ProjectView struct {
	ID            uuid.UUID
	Name          string
	RepoURL       string
	Branch        string
	LastPollError string
	ProductID     *uuid.UUID
	DependsOn     []uuid.UUID
	Status        build.Status
	Weather       stats.Weather
	SuccessRate   float64
	Success       int
	Failed        int
	MeanDuration  time.Duration
}

type ProductView struct {
	ID           uuid.UUID
	Name         string
	Status       build.Status
	SuccessRate  float64
	Success      int
	Failed       int
	MeanDuration time.Duration
}

type Edge struct {
	From uuid.UUID
	To   uuid.UUID
}

type GraphView struct {
	Nodes []ProjectView
	Edges []Edge
}

type BuildView struct {
	ID          uuid.UUID
	RunID       uuid.UUID
	ProjectID   uuid.UUID
	ProjectName string
	Commit      string
	Reason      string
	Cause       string
	Status      build.Status
	QueuedAt    time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
	Steps       []build.Step
}

type StatsView struct {
	Success      int
	Failed       int
	Rate         float64
	MeanDuration time.Duration
	Products     []ProductView
	Projects     []ProjectView
}

type projectStanding struct {
	weather      stats.Weather
	rate         float64
	success      int
	failed       int
	meanDuration time.Duration
}

func toProjectView(p *project.Project, status build.Status, standing projectStanding) ProjectView {
	weather := standing.weather
	if weather == "" {
		weather = stats.WeatherNone
	}
	return ProjectView{
		ID:            p.ID(),
		Name:          p.Name().String(),
		RepoURL:       p.RepoURL().String(),
		Branch:        p.Branch().String(),
		LastPollError: p.LastPollError(),
		ProductID:     p.ProductID(),
		DependsOn:     p.DependsOn(),
		Status:        status,
		Weather:       weather,
		SuccessRate:   standing.rate,
		Success:       standing.success,
		Failed:        standing.failed,
		MeanDuration:  standing.meanDuration,
	}
}

func toBuildView(b *build.Build, steps []build.Step, cause string) BuildView {
	return BuildView{
		ID:          b.ID(),
		RunID:       b.RunID(),
		ProjectID:   b.ProjectID(),
		ProjectName: b.ProjectName(),
		Commit:      b.Commit(),
		Reason:      b.Reason(),
		Cause:       cause,
		Status:      b.Status(),
		QueuedAt:    b.QueuedAt(),
		StartedAt:   b.StartedAt(),
		FinishedAt:  b.FinishedAt(),
		Steps:       steps,
	}
}

func standings(products []*stats.Product, projects []*stats.Project) map[uuid.UUID]projectStanding {
	all := append([]*stats.Project(nil), projects...)
	for _, product := range products {
		all = append(all, product.Projects...)
	}
	out := make(map[uuid.UUID]projectStanding, len(all))
	for _, p := range all {
		var stability stats.Stability
		var counter stats.Counter
		p.Accept(&stability)
		p.Accept(&counter)
		out[p.ID] = projectStanding{
			weather:      stability.Weather(),
			rate:         counter.Rate(),
			success:      counter.Success,
			failed:       counter.Failed,
			meanDuration: counter.MeanDuration(),
		}
	}
	return out
}

func productSummary(p *stats.Product) ProductView {
	var health stats.Health
	var counter stats.Counter
	p.Accept(&health)
	p.Accept(&counter)
	return ProductView{
		ID:           p.ID,
		Name:         p.Name,
		Status:       health.Status(),
		SuccessRate:  counter.Rate(),
		Success:      counter.Success,
		Failed:       counter.Failed,
		MeanDuration: counter.MeanDuration(),
	}
}
