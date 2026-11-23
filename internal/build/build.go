package build

import (
	"slices"
	"time"
	"uuid"
)

const reasonWorkerUnavailable = "worker unavailable"

type DepRef struct {
	ProjectID uuid.UUID
	Name      string
	RepoURL   string
	Commit    string
}

type Build struct {
	id          uuid.UUID
	runID       uuid.UUID
	projectID   uuid.UUID
	projectName string
	repoURL     string
	branch      string
	commit      string
	deps        []DepRef
	reason      string
	workerID    string
	state       State
	queuedAt    time.Time
	startedAt   *time.Time
	finishedAt  *time.Time
	heartbeatAt *time.Time

	events []Event
}

type Update func(*Build) error

type Snapshot struct {
	ID          uuid.UUID
	RunID       uuid.UUID
	ProjectID   uuid.UUID
	ProjectName string
	RepoURL     string
	Branch      string
	Commit      string
	Reason      string
	WorkerID    string
	Status      Status
	Deps        []DepRef
	QueuedAt    time.Time
	StartedAt   *time.Time
	FinishedAt  *time.Time
	HeartbeatAt *time.Time
}

func New(runID, projectID uuid.UUID, projectName, repoURL, branch, commit string, deps []DepRef) *Build {
	id := uuid.NewV7()
	now := time.Now().UTC()
	b := &Build{
		id:          id,
		runID:       runID,
		projectID:   projectID,
		projectName: projectName,
		repoURL:     repoURL,
		branch:      branch,
		commit:      commit,
		deps:        slices.Clone(deps),
		state:       queuedState{},
		queuedAt:    now,
	}
	b.events = append(b.events, StatusChanged{
		EventMeta: newEventMeta(id, now),
		RunID:     runID,
		ProjectID: projectID,
		Status:    StatusQueued,
	})
	return b
}

func Restore(s Snapshot) (*Build, error) {
	state, err := ParseStatus(s.Status)
	if err != nil {
		return nil, err
	}
	return &Build{
		id:          s.ID,
		runID:       s.RunID,
		projectID:   s.ProjectID,
		projectName: s.ProjectName,
		repoURL:     s.RepoURL,
		branch:      s.Branch,
		commit:      s.Commit,
		deps:        slices.Clone(s.Deps),
		reason:      s.Reason,
		workerID:    s.WorkerID,
		state:       state,
		queuedAt:    s.QueuedAt,
		startedAt:   copyTime(s.StartedAt),
		finishedAt:  copyTime(s.FinishedAt),
		heartbeatAt: copyTime(s.HeartbeatAt),
	}, nil
}

func (b *Build) Snapshot() Snapshot {
	return Snapshot{
		ID:          b.id,
		RunID:       b.runID,
		ProjectID:   b.projectID,
		ProjectName: b.projectName,
		RepoURL:     b.repoURL,
		Branch:      b.branch,
		Commit:      b.commit,
		Reason:      b.reason,
		WorkerID:    b.workerID,
		Status:      b.state.Status(),
		Deps:        slices.Clone(b.deps),
		QueuedAt:    b.queuedAt,
		StartedAt:   copyTime(b.startedAt),
		FinishedAt:  copyTime(b.finishedAt),
		HeartbeatAt: copyTime(b.heartbeatAt),
	}
}

func (b *Build) ID() uuid.UUID { return b.id }

func (b *Build) RunID() uuid.UUID { return b.runID }

func (b *Build) ProjectID() uuid.UUID { return b.projectID }

func (b *Build) ProjectName() string { return b.projectName }

func (b *Build) RepoURL() string { return b.repoURL }

func (b *Build) Branch() string { return b.branch }

func (b *Build) Commit() string { return b.commit }

func (b *Build) Deps() []DepRef { return slices.Clone(b.deps) }

func (b *Build) Reason() string { return b.reason }

func (b *Build) WorkerID() string { return b.workerID }

func (b *Build) Status() Status { return b.state.Status() }

func (b *Build) QueuedAt() time.Time { return b.queuedAt }

func (b *Build) StartedAt() *time.Time { return copyTime(b.startedAt) }

func (b *Build) FinishedAt() *time.Time { return copyTime(b.finishedAt) }

func (b *Build) HeartbeatAt() *time.Time { return copyTime(b.heartbeatAt) }

func (b *Build) Start(workerID string, now time.Time) error {
	next, err := b.state.Start()
	if err != nil {
		return err
	}
	b.moveTo(next, now)
	b.workerID = workerID
	b.startedAt = &now
	b.heartbeatAt = &now
	return nil
}

func (b *Build) Heartbeat(workerID string, now time.Time) error {
	if b.leaseLost(workerID) {
		return ErrLeaseLost
	}
	b.heartbeatAt = &now
	return nil
}

func (b *Build) Finish(workerID string, success bool, reason string, now time.Time) error {
	if b.leaseLost(workerID) {
		return ErrLeaseLost
	}
	transition := b.state.Fail
	if success {
		transition = b.state.Succeed
	}
	next, err := transition()
	if err != nil {
		return err
	}
	b.moveTo(next, now)
	b.reason = reason
	b.finishedAt = &now
	return nil
}

func (b *Build) Skip(reason string, now time.Time) error {
	next, err := b.state.Skip()
	if err != nil {
		return err
	}
	b.moveTo(next, now)
	b.reason = reason
	b.finishedAt = &now
	return nil
}

func (b *Build) Expire(now time.Time, timeout time.Duration) bool {
	if b.state.Status() != StatusRunning {
		return false
	}
	last := b.startedAt
	if b.heartbeatAt != nil {
		last = b.heartbeatAt
	}
	if last == nil || now.Sub(*last) <= timeout {
		return false
	}
	next, err := b.state.Fail()
	if err != nil {
		return false
	}
	b.moveTo(next, now)
	b.reason = reasonWorkerUnavailable
	b.finishedAt = &now
	return true
}

func (b *Build) Events() []Event {
	return slices.Clone(b.events)
}

func (b *Build) leaseLost(workerID string) bool {
	return b.state.Status() != StatusRunning || b.workerID != workerID
}

func (b *Build) moveTo(next State, now time.Time) {
	b.state = next
	b.events = append(b.events, StatusChanged{
		EventMeta: newEventMeta(b.id, now),
		RunID:     b.runID,
		ProjectID: b.projectID,
		Status:    next.Status(),
	})
}

func copyTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	c := *t
	return &c
}
