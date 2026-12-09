package build

import (
	"time"
	"uuid"
)

type EventMeta struct {
	ID          uuid.UUID
	AggregateID uuid.UUID
	OccurredAt  time.Time
}

func newEventMeta(aggregateID uuid.UUID, at time.Time) EventMeta {
	return EventMeta{ID: uuid.NewV7(), AggregateID: aggregateID, OccurredAt: at}
}

func (m EventMeta) Meta() EventMeta {
	return m
}

type Event interface {
	Meta() EventMeta
	isEvent()
}

type StatusChanged struct {
	EventMeta
	RunID     uuid.UUID
	ProjectID uuid.UUID
	Status    Status
}

func (StatusChanged) isEvent() {}
