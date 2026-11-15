package build

import (
	"time"
	"uuid"
)

const (
	CauseManual  = "manual"
	CausePoll    = "poll"
	CauseWelcome = "welcome"
)

type Run struct {
	ID          uuid.UUID
	InitiatorID uuid.UUID
	Cause       string
	CreatedAt   time.Time
}

func NewRun(initiator uuid.UUID, cause string) Run {
	id := uuid.NewV7()
	return Run{ID: id, InitiatorID: initiator, Cause: cause, CreatedAt: time.Now().UTC()}
}
