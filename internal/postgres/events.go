package postgres

import (
	"context"
	"fmt"

	"github.com/voloshmiak/ci-server/internal/build"
)

const (
	buildEventsChannel = "build_events"
	buildLogsChannel   = "build_logs"
)

type eventPublisher struct{ sql sqlExecutor }

func (p *eventPublisher) Publish(ctx context.Context, events ...build.Event) error {
	query := `SELECT pg_notify('` + buildEventsChannel + `', $1)`

	for _, e := range events {
		if _, err := p.sql.ExecContext(ctx, query, e.Meta().AggregateID.String()); err != nil {
			return fmt.Errorf("notify build event: %w", err)
		}
	}
	return nil
}
