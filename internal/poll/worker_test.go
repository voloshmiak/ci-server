package poll_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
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

func startWorker(t *testing.T, w *poll.Worker) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	return func() {
		t.Helper()
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Run() error: %v", err)
		}
	}
}

func TestPollWorkerTicks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		uc := &fakePoll{}
		stop := startWorker(t, poll.NewWorker(uc, poll.Options{Interval: time.Minute}))

		for want := int32(1); want <= 3; want++ {
			synctest.Wait()
			if got := uc.calls.Load(); got != want {
				t.Errorf("Execute called %d times, want %d", got, want)
			}
			time.Sleep(time.Minute)
		}
		stop()
	})
}

func TestPollWorkerSurvivesErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		uc := &fakePoll{err: errors.New("boom")}
		stop := startWorker(t, poll.NewWorker(uc, poll.Options{Interval: time.Minute}))

		time.Sleep(2 * time.Minute)
		synctest.Wait()
		stop()

		if got := uc.calls.Load(); got != 3 {
			t.Errorf("Execute called %d times after errors, want 3", got)
		}
	})
}

func TestPollWorkerDefaultsInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		uc := &fakePoll{}
		stop := startWorker(t, poll.NewWorker(uc, poll.Options{}))

		time.Sleep(60*time.Second - time.Nanosecond)
		synctest.Wait()
		if got := uc.calls.Load(); got != 1 {
			t.Errorf("Execute called %d times before the default interval, want 1", got)
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if got := uc.calls.Load(); got != 2 {
			t.Errorf("Execute called %d times after the default interval, want 2", got)
		}
		stop()
	})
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
	synctest.Test(t, func(t *testing.T) {
		uc := &blockingPoll{started: make(chan struct{}, 1), finished: make(chan error, 1)}
		stop := startWorker(t, poll.NewWorker(uc, poll.Options{Interval: time.Minute}))
		defer stop()
		<-uc.started
		start := time.Now()

		select {
		case err := <-uc.finished:
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("tick ended with %v, want context.DeadlineExceeded", err)
			}
			if elapsed := time.Since(start); elapsed != 5*time.Minute {
				t.Errorf("stuck tick interrupted after %v, want 5m", elapsed)
			}
		case <-time.After(time.Hour):
			t.Fatal("a stuck tick was not interrupted")
		}
	})
}
