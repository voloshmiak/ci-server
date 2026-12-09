package usecase

import (
	"context"
	"errors"
	"slices"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

var ErrAlreadyActive = errors.New("project already has an active build")

type RunRequest struct {
	ProjectID uuid.UUID
	Cause     string
}

type graphSource interface {
	Graph(context.Context) (*project.Graph, error)
}

type TriggerRun struct {
	tx     TransactionProvider
	graphs graphSource
	heads  Heads
	coord  *Coordinator
}

func NewTriggerRun(tx TransactionProvider, graphs graphSource, heads Heads, coord *Coordinator) *TriggerRun {
	return &TriggerRun{tx: tx, graphs: graphs, heads: heads, coord: coord}
}

func (t *TriggerRun) Execute(ctx context.Context, req RunRequest) (uuid.UUID, error) {
	observed, err := t.graphs.Graph(ctx)
	if err != nil {
		return uuid.UUID{}, err
	}
	if _, ok := observed.Project(req.ProjectID); !ok {
		return uuid.UUID{}, project.ErrNotFound
	}
	pinned := pinHeads(ctx, observed, t.heads, relatedProjects(observed, req.ProjectID))

	var run build.Run
	err = t.tx.Transact(ctx, func(a Adapters) error {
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
		planned := graph.Plan(req.ProjectID, pinned.commits, lastSuccess)
		plan, err := withoutActive(ctx, a, planned)
		if err != nil {
			return err
		}
		if len(plan) == 0 {
			return ErrAlreadyActive
		}
		pinned.deferUnqueued(planned, plan)

		run = build.NewRun(req.ProjectID, req.Cause)
		builds := make([]*build.Build, 0, len(plan))
		for _, id := range plan {
			queued, err := queueBuild(graph, pinned, run.ID, id)
			if err != nil {
				return err
			}
			builds = append(builds, queued)
		}
		if err = a.Builds.AddRun(ctx, run, builds); err != nil {
			return err
		}
		if err = recordLastSeen(ctx, a, graph, pinned); err != nil {
			return err
		}
		return t.coord.Handle(ctx, a, queuedEvents(builds))
	})
	if err != nil {
		return uuid.UUID{}, err
	}
	return run.ID, nil
}

func relatedProjects(graph *project.Graph, initiator uuid.UUID) []uuid.UUID {
	related := append([]uuid.UUID{initiator}, graph.Upstream(initiator)...)
	for _, downstream := range graph.Downstream(initiator) {
		related = append(related, downstream)
		related = append(related, graph.Upstream(downstream)...)
	}
	return related
}

func withoutActive(ctx context.Context, a Adapters, plan []uuid.UUID) ([]uuid.UUID, error) {
	idle := make([]uuid.UUID, 0, len(plan))
	for _, id := range plan {
		active, err := a.Builds.HasActive(ctx, id)
		if err != nil {
			return nil, err
		}
		if !active {
			idle = append(idle, id)
		}
	}
	return idle, nil
}

func queueBuild(graph *project.Graph, pinned *pinnedHeads, runID, id uuid.UUID) (*build.Build, error) {
	p, ok := graph.Project(id)
	if !ok {
		return nil, project.ErrNotFound
	}
	upstream := graph.Upstream(id)
	deps := make([]build.DepRef, 0, len(upstream))
	for _, depID := range upstream {
		dep, ok := graph.Project(depID)
		if !ok {
			return nil, project.ErrNotFound
		}
		deps = append(deps, build.DepRef{
			ProjectID: depID,
			Name:      dep.Name().String(),
			RepoURL:   dep.RepoURL().String(),
			Commit:    pinned.commits[depID],
		})
	}
	return build.New(runID, id, p.Name().String(), p.RepoURL().String(), p.Branch().String(), pinned.commits[id], deps), nil
}

func queuedEvents(builds []*build.Build) []build.Event {
	var events []build.Event
	for _, b := range builds {
		events = append(events, b.Events()...)
	}
	return events
}

func recordLastSeen(ctx context.Context, a Adapters, graph *project.Graph, pinned *pinnedHeads) error {
	for _, id := range pinned.reachable {
		if _, ok := graph.Project(id); !ok || pinned.deferred[id] {
			continue
		}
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
	commits   map[uuid.UUID]string
	reachable []uuid.UUID
	deferred  map[uuid.UUID]bool
}

func pinHeads(ctx context.Context, graph *project.Graph, source Heads, ids []uuid.UUID) *pinnedHeads {
	pinned := &pinnedHeads{commits: make(map[uuid.UUID]string, len(ids)), deferred: make(map[uuid.UUID]bool)}
	for _, id := range ids {
		if _, done := pinned.commits[id]; done {
			continue
		}
		target, ok := graph.Project(id)
		if !ok {
			continue
		}
		commit, err := source.Head(ctx, target.RepoURL().String(), target.Branch().String())
		if err != nil {
			pinned.commits[id] = ""
			continue
		}
		pinned.commits[id] = commit
		pinned.reachable = append(pinned.reachable, id)
	}
	return pinned
}

func (p *pinnedHeads) deferUnqueued(planned, queued []uuid.UUID) {
	for _, id := range planned {
		if !slices.Contains(queued, id) {
			p.deferred[id] = true
		}
	}
}
