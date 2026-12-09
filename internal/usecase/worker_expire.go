package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
)

var errStillAlive = errors.New("worker is still alive")

type ExpireWorkers struct {
	tx      TransactionProvider
	coord   *Coordinator
	timeout time.Duration
}

func NewExpireWorkers(tx TransactionProvider, coord *Coordinator, timeout time.Duration) *ExpireWorkers {
	return &ExpireWorkers{tx: tx, coord: coord, timeout: timeout}
}

func (e *ExpireWorkers) Execute(ctx context.Context, now time.Time) (int, error) {
	expired := 0
	err := e.tx.Transact(ctx, func(a Adapters) error {
		expired = 0
		if err := lockGraph(ctx, a); err != nil {
			return err
		}
		running, err := a.Builds.Running(ctx)
		if err != nil {
			return err
		}
		for _, candidate := range running {
			updated, err := a.Builds.UpdateByID(ctx, candidate.ID(), func(b *build.Build) error {
				if !b.Expire(now, e.timeout) {
					return errStillAlive
				}
				return nil
			})
			if errors.Is(err, errStillAlive) {
				continue
			}
			if err != nil {
				return err
			}
			expired++
			if err = e.coord.Handle(ctx, a, updated.Events()); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return expired, nil
}
