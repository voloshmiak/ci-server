package usecase

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

type Coordinator struct{}

func NewCoordinator() *Coordinator {
	return &Coordinator{}
}

func (c *Coordinator) Handle(ctx context.Context, a Adapters, events []build.Event) error {
	var graph *project.Graph
	pending := slices.Clone(events)
	for len(pending) > 0 {
		event := pending[0]
		pending = pending[1:]
		if err := a.Events.Publish(ctx, event); err != nil {
			return err
		}
		changed, ok := event.(build.StatusChanged)
		if !ok || !didNotSucceed(changed.Status) {
			continue
		}
		if graph == nil {
			var err error
			if graph, err = a.Projects.Graph(ctx); err != nil {
				return err
			}
		}
		skipped, err := skipDependents(ctx, a, graph, changed)
		if err != nil {
			return err
		}
		pending = append(pending, skipped...)
	}
	return nil
}

func lockGraph(ctx context.Context, a Adapters) error {
	_, err := a.Projects.Graph(ctx)
	return err
}

func didNotSucceed(status build.Status) bool {
	return status == build.StatusFailed || status == build.StatusSkipped
}

func skipDependents(ctx context.Context, a Adapters, graph *project.Graph, changed build.StatusChanged) ([]build.Event, error) {
	origin, ok := graph.Project(changed.ProjectID)
	if !ok {
		return nil, nil
	}
	dependents := graph.Downstream(changed.ProjectID)
	queued, err := a.Builds.QueuedInRun(ctx, changed.RunID)
	if err != nil {
		return nil, err
	}
	reason := fmt.Sprintf("dependency %s did not succeed", origin.Name())
	var events []build.Event
	for _, candidate := range queued {
		if !slices.Contains(dependents, candidate.ProjectID()) {
			continue
		}
		skipped, err := a.Builds.UpdateByID(ctx, candidate.ID(), skipBuild(reason))
		if err != nil {
			return nil, err
		}
		events = append(events, skipped.Events()...)
	}
	return events, nil
}

func skipBuild(reason string) build.Update {
	return func(b *build.Build) error {
		if b.Status() != build.StatusQueued {
			return nil
		}
		return b.Skip(reason, time.Now().UTC())
	}
}
