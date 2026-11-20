package stats

import (
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type Build struct {
	Status   build.Status
	Duration time.Duration
}

type Project struct {
	ID     uuid.UUID
	Name   string
	Builds []*Build
}

type Product struct {
	ID       uuid.UUID
	Name     string
	Projects []*Project
}

func (b *Build) Accept(v Visitor) {
	v.VisitBuild(b)
}

func (p *Project) Accept(v Visitor) {
	v.VisitProject(p)
	for _, b := range p.Builds {
		b.Accept(v)
	}
}

func (p *Product) Accept(v Visitor) {
	v.VisitProduct(p)
	for _, project := range p.Projects {
		project.Accept(v)
	}
}
