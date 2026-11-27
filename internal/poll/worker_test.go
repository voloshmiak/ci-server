package poll_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/voloshmiak/ci-server/internal/poll"
)

type fakePoll struct {
	calls atomic.Int32
	err   error
}

func (f *fakePoll) Execute(context.Context) error {
	f.calls.Add(1)
	return f.err
}

func TestPollWorkerTicks(t *testing.T) {
	uc := &fakePoll{}
	w := poll.NewWorker(uc, poll.Options{Interval: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for uc.calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()

	if err := <-done; err != nil {
		t.Errorf("Run() error: %v", err)
	}
	if got := uc.calls.Load(); got < 3 {
		t.Errorf("Execute called %d times, want at least 3", got)
	}
}

func TestPollWorkerSurvivesErrors(t *testing.T) {
	uc := &fakePoll{err: errors.New("boom")}
	w := poll.NewWorker(uc, poll.Options{Interval: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for uc.calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()

	if err := <-done; err != nil {
		t.Errorf("Run() error: %v", err)
	}
	if got := uc.calls.Load(); got < 2 {
		t.Errorf("Execute called %d times after errors, want at least 2", got)
	}
}

func TestPollWorkerDefaultsInterval(t *testing.T) {
	uc := &fakePoll{}
	w := poll.NewWorker(uc, poll.Options{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run() error: %v", err)
	}
	if got := uc.calls.Load(); got != 1 {
		t.Errorf("Execute called %d times with default interval, want 1", got)
	}
}

type blockingPoll struct {
	started  chan struct{}
	finished chan error
}

func (b *blockingPoll) Execute(ctx context.Context) error {
	b.started <- struct{}{}
	<-ctx.Done()
	b.finished <- ctx.Err()
	return ctx.Err()
}

func TestPollWorkerBoundsEachTick(t *testing.T) {
	uc := &blockingPoll{started: make(chan struct{}, 1), finished: make(chan error, 1)}
	w := poll.NewWorker(uc, poll.Options{Interval: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() { _ = w.Run(ctx) }()
	<-uc.started

	select {
	case err := <-uc.finished:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("tick ended with %v, want context.DeadlineExceeded", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a stuck tick was not interrupted")
	}
}
