package build

import "time"

type Step struct {
	Name      string
	Status    string
	StartedAt time.Time
	Duration  time.Duration
}
