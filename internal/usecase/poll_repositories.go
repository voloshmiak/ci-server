package usecase

import (
	"context"
	"errors"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
)

type runTrigger interface {
	Execute(context.Context, RunRequest) (uuid.UUID, error)
}

type PollRepositories struct {
	graphs  graphSource
	heads   Heads
	trigger runTrigger
	tx      TransactionProvider
}

func NewPollRepositories(graphs graphSource, heads Heads, trigger runTrigger, tx TransactionProvider) *PollRepositories {
	return &PollRepositories{graphs: graphs, heads: heads, trigger: trigger, tx: tx}
}

func (p *PollRepositories) Execute(ctx context.Context) error {
	graph, err := p.graphs.Graph(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, id := range graph.Order() {
		target, ok := graph.Project(id)
		if !ok {
			continue
		}
		if err = p.poll(ctx, target); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (p *PollRepositories) poll(ctx context.Context, target *project.Project) error {
	head, err := p.heads.Head(ctx, target.RepoURL().String(), target.Branch().String())
	if err != nil {
		return p.recordPoll(ctx, target.ID(), "", err)
	}
	if head == target.LastSeenCommit() {
		return p.clearPollError(ctx, target)
	}
	active, err := p.hasActive(ctx, target.ID())
	if err != nil {
		return err
	}
	if active {
		return p.clearPollError(ctx, target)
	}
	_, err = p.trigger.Execute(ctx, RunRequest{ProjectID: target.ID(), Cause: build.CausePoll})
	if errors.Is(err, ErrAlreadyActive) {
		return nil
	}
	return err
}

func (p *PollRepositories) clearPollError(ctx context.Context, target *project.Project) error {
	if target.LastPollError() == "" {
		return nil
	}
	return p.recordPoll(ctx, target.ID(), target.LastSeenCommit(), nil)
}

func (p *PollRepositories) hasActive(ctx context.Context, id uuid.UUID) (bool, error) {
	active := false
	err := p.tx.Transact(ctx, func(a Adapters) error {
		var err error
		active, err = a.Builds.HasActive(ctx, id)
		return err
	})
	return active, err
}

func (p *PollRepositories) recordPoll(ctx context.Context, id uuid.UUID, commit string, pollErr error) error {
	return p.tx.Transact(ctx, func(a Adapters) error {
		_, err := a.Projects.UpdateByID(ctx, id, func(target *project.Project) error {
			target.RecordPoll(commit, pollErr)
			return nil
		})
		return err
	})
}
