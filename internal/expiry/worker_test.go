package expiry_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/voloshmiak/ci-server/internal/expiry"
)

type fakeExpire struct {
	mu    sync.Mutex
	times []time.Time
	err   error
}

func (f *fakeExpire) Execute(_ context.Context, now time.Time) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.times = append(f.times, now)
	return 0, f.err
}

func (f *fakeExpire) seen() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Time(nil), f.times...)
}

func runUntil(t *testing.T, uc *fakeExpire, calls int) {
	t.Helper()
	w := expiry.NewWorker(uc, expiry.Options{Interval: 10 * time.Millisecond})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for len(uc.seen()) < calls && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run() error: %v", err)
	}
}

func TestExpiryWorkerPassesNow(t *testing.T) {
	uc := &fakeExpire{}
	before := time.Now().UTC()

	runUntil(t, uc, 3)

	seen := uc.seen()
	if len(seen) < 3 {
		t.Fatalf("Execute called %d times, want at least 3", len(seen))
	}
	for i, got := range seen {
		if got.Before(before) || got.Location() != time.UTC {
			t.Errorf("call %d: now = %v, want UTC time not before %v", i, got, before)
		}
	}
}

func TestExpiryWorkerSurvivesErrors(t *testing.T) {
	uc := &fakeExpire{err: errors.New("boom")}

	runUntil(t, uc, 2)

	if got := len(uc.seen()); got < 2 {
		t.Errorf("Execute called %d times after errors, want at least 2", got)
	}
}

func TestExpiryWorkerDefaultsInterval(t *testing.T) {
	uc := &fakeExpire{}
	w := expiry.NewWorker(uc, expiry.Options{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run() error: %v", err)
	}
	if got := len(uc.seen()); got != 1 {
		t.Errorf("Execute called %d times with default interval, want 1", got)
	}
}
