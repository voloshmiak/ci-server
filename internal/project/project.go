package project

import (
	"slices"
	"time"
	"uuid"
)

type Project struct {
	id             uuid.UUID
	name           Name
	repoURL        RepoURL
	branch         Branch
	productID      *uuid.UUID
	dependsOn      []uuid.UUID
	lastSeenCommit string
	lastPollError  string
	createdAt      time.Time
}

type Update func(*Project) error

type Snapshot struct {
	ID             uuid.UUID
	Name           Name
	RepoURL        RepoURL
	Branch         Branch
	ProductID      *uuid.UUID
	DependsOn      []uuid.UUID
	LastSeenCommit string
	LastPollError  string
	CreatedAt      time.Time
}

func New(name Name, repo RepoURL, branch Branch, productID *uuid.UUID) *Project {
	return &Project{
		id:        uuid.NewV7(),
		name:      name,
		repoURL:   repo,
		branch:    branch,
		productID: productID,
		createdAt: time.Now().UTC(),
	}
}

func Restore(s Snapshot) *Project {
	return &Project{
		id:             s.ID,
		name:           s.Name,
		repoURL:        s.RepoURL,
		branch:         s.Branch,
		productID:      s.ProductID,
		dependsOn:      slices.Clone(s.DependsOn),
		lastSeenCommit: s.LastSeenCommit,
		lastPollError:  s.LastPollError,
		createdAt:      s.CreatedAt,
	}
}

func (p *Project) Snapshot() Snapshot {
	return Snapshot{
		ID:             p.id,
		Name:           p.name,
		RepoURL:        p.repoURL,
		Branch:         p.branch,
		ProductID:      p.productID,
		DependsOn:      slices.Clone(p.dependsOn),
		LastSeenCommit: p.lastSeenCommit,
		LastPollError:  p.lastPollError,
		CreatedAt:      p.createdAt,
	}
}

func (p *Project) ID() uuid.UUID { return p.id }

func (p *Project) Name() Name { return p.name }

func (p *Project) RepoURL() RepoURL { return p.repoURL }

func (p *Project) Branch() Branch { return p.branch }

func (p *Project) ProductID() *uuid.UUID { return p.productID }

func (p *Project) DependsOn() []uuid.UUID { return slices.Clone(p.dependsOn) }

func (p *Project) LastSeenCommit() string { return p.lastSeenCommit }

func (p *Project) LastPollError() string { return p.lastPollError }

func (p *Project) CreatedAt() time.Time { return p.createdAt }

func (p *Project) RecordPoll(commit string, pollErr error) {
	if pollErr != nil {
		p.lastPollError = pollErr.Error()
		return
	}
	p.lastSeenCommit = commit
	p.lastPollError = ""
}

func (p *Project) setDependsOn(deps []uuid.UUID) { p.dependsOn = slices.Clone(deps) }
