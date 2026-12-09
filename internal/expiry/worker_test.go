package expiry_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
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

func runFor(t *testing.T, uc *fakeExpire, opts expiry.Options, d time.Duration) {
	t.Helper()
	w := expiry.NewWorker(uc, opts)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()

	time.Sleep(d)
	synctest.Wait()
	cancel()
	if err := <-done; err != nil {
		t.Errorf("Run() error: %v", err)
	}
}

func TestExpiryWorkerPassesNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		uc := &fakeExpire{}
		start := time.Now().UTC()

		runFor(t, uc, expiry.Options{Interval: 15 * time.Second}, 30*time.Second)

		seen := uc.seen()
		if len(seen) != 3 {
			t.Fatalf("Execute called %d times, want 3", len(seen))
		}
		for i, got := range seen {
			want := start.Add(time.Duration(i) * 15 * time.Second)
			if !got.Equal(want) || got.Location() != time.UTC {
				t.Errorf("call %d: now = %v, want UTC time %v", i, got, want)
			}
		}
	})
}

func TestExpiryWorkerSurvivesErrors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		uc := &fakeExpire{err: errors.New("boom")}

		runFor(t, uc, expiry.Options{Interval: 15 * time.Second}, 30*time.Second)

		if got := len(uc.seen()); got != 3 {
			t.Errorf("Execute called %d times after errors, want 3", got)
		}
	})
}

func TestExpiryWorkerDefaultsInterval(t *testing.T) {
	tests := []struct {
		name string
		run  time.Duration
		want int
	}{
		{name: "before the default interval", run: 15*time.Second - time.Nanosecond, want: 1},
		{name: "at the default interval", run: 15 * time.Second, want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				uc := &fakeExpire{}

				runFor(t, uc, expiry.Options{}, tt.run)

				if got := len(uc.seen()); got != tt.want {
					t.Errorf("Execute called %d times with default interval, want %d", got, tt.want)
				}
			})
		})
	}
}
