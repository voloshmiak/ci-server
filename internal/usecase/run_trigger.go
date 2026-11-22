package usecase

import (
	"context"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

type RunRequest struct {
	ProjectID uuid.UUID
	Cause     string
}

type TriggerRun struct {
	tx    TransactionProvider
	heads Heads
	coord *Coordinator
}

func NewTriggerRun(tx TransactionProvider, heads Heads, coord *Coordinator) *TriggerRun {
	return &TriggerRun{tx: tx, heads: heads, coord: coord}
}

func (t *TriggerRun) Execute(ctx context.Context, req RunRequest) (uuid.UUID, error) {
	var run build.Run
	err := t.tx.Transact(ctx, func(a Adapters) error {
		graph, err := a.Projects.Graph(ctx)
		if err != nil {
			return err
		}
		if _, ok := graph.Project(req.ProjectID); !ok {
			return project.ErrNotFound
		}
		lastSuccess, err := a.Builds.LastSuccessCommits(ctx)
		if err != nil {
			return err
		}
		pinned := newPinnedHeads(graph, t.heads)
		pinned.pin(ctx, append([]uuid.UUID{req.ProjectID}, graph.Upstream(req.ProjectID)...)...)
		plan := graph.Plan(req.ProjectID, pinned.commits, lastSuccess)

		run = build.NewRun(req.ProjectID, req.Cause)
		builds := make([]*build.Build, 0, len(plan))
		for _, id := range plan {
			builds = append(builds, queueBuild(ctx, graph, pinned, run.ID, id))
		}
		if err = a.Builds.AddRun(ctx, run, builds); err != nil {
			return err
		}
		return recordLastSeen(ctx, a, pinned)
	})
	if err != nil {
		return uuid.UUID{}, err
	}
	return run.ID, nil
}

func queueBuild(ctx context.Context, graph *project.Graph, pinned *pinnedHeads, runID, id uuid.UUID) *build.Build {
	p, _ := graph.Project(id)
	upstream := graph.Upstream(id)
	pinned.pin(ctx, append([]uuid.UUID{id}, upstream...)...)
	deps := make([]build.DepRef, 0, len(upstream))
	for _, depID := range upstream {
		dep, _ := graph.Project(depID)
		deps = append(deps, build.DepRef{
			ProjectID: depID,
			Name:      dep.Name().String(),
			RepoURL:   dep.RepoURL().String(),
			Commit:    pinned.commits[depID],
		})
	}
	return build.New(runID, id, p.Name().String(), p.RepoURL().String(), p.Branch().String(), pinned.commits[id], deps)
}

func recordLastSeen(ctx context.Context, a Adapters, pinned *pinnedHeads) error {
	for _, id := range pinned.reachable {
		commit := pinned.commits[id]
		_, err := a.Projects.UpdateByID(ctx, id, func(p *project.Project) error {
			p.RecordPoll(commit, nil)
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

type pinnedHeads struct {
	graph     *project.Graph
	source    Heads
	commits   map[uuid.UUID]string
	reachable []uuid.UUID
}

func newPinnedHeads(graph *project.Graph, source Heads) *pinnedHeads {
	return &pinnedHeads{graph: graph, source: source, commits: make(map[uuid.UUID]string)}
}

func (p *pinnedHeads) pin(ctx context.Context, ids ...uuid.UUID) {
	for _, id := range ids {
		if _, done := p.commits[id]; done {
			continue
		}
		target, _ := p.graph.Project(id)
		commit, err := p.source.Head(ctx, target.RepoURL().String(), target.Branch().String())
		if err != nil {
			p.commits[id] = ""
			continue
		}
		p.commits[id] = commit
		p.reachable = append(p.reachable, id)
	}
}
