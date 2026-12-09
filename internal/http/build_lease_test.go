package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type buildLeaserFunc func(context.Context, string, time.Time) (*usecase.Assignment, error)

func (f buildLeaserFunc) Execute(ctx context.Context, workerID string, now time.Time) (*usecase.Assignment, error) {
	return f(ctx, workerID, now)
}

func leaseRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/v1/lease", strings.NewReader(body))
}

func TestLeaseServeHTTP(t *testing.T) {
	id := uuid.New()
	assignment := &usecase.Assignment{
		BuildID: id,
		Project: pipeline.Source{Name: "api", RepoURL: "/repos/api", Branch: "main", Commit: "abc"},
		Deps:    []pipeline.Source{{Name: "core", RepoURL: "/repos/core", Commit: "def"}},
	}
	wantBody := `{"buildId":"` + id.String() + `","project":{"name":"api","repoUrl":"/repos/api","branch":"main","commit":"abc"},"deps":[{"name":"core","repoUrl":"/repos/core","commit":"def"}]}`
	tests := []struct {
		name       string
		got        *usecase.Assignment
		ucErr      error
		wantStatus int
		wantBody   string
	}{
		{name: "assignment", got: assignment, wantStatus: http.StatusOK, wantBody: wantBody},
		{name: "unexpected error", ucErr: errors.New("private database details"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"internal server error"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := leaseRequest(t, `{"workerId":"w1"}`)
			var calls int
			uc := buildLeaserFunc(func(ctx context.Context, workerID string, _ time.Time) (*usecase.Assignment, error) {
				calls++
				if ctx != req.Context() {
					t.Errorf("Execute() got context %v, want request context", ctx)
				}
				if workerID != "w1" {
					t.Errorf("Execute() workerID = %q, want w1", workerID)
				}
				return tt.got, tt.ucErr
			})
			rec := httptest.NewRecorder()
			NewLeaseBuild(uc, LeaseOptions{Wait: time.Second, PollInterval: time.Millisecond}).ServeHTTP(rec, req)
			if calls != 1 {
				t.Errorf("Execute() calls = %d, want 1", calls)
			}
			if diff := cmp.Diff(jsonResponse(t, tt.wantStatus, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("LeaseBuild.ServeHTTP() response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLeaseRejectsBadInput(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantBody string
	}{
		{name: "malformed body", body: `{`, wantBody: `{"error":"invalid request body"}`},
		{name: "empty worker id", body: `{"workerId":""}`, wantBody: `{"error":"workerId must not be empty"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := buildLeaserFunc(func(context.Context, string, time.Time) (*usecase.Assignment, error) {
				t.Error("Execute() called, want no call")
				return nil, nil
			})
			rec := httptest.NewRecorder()
			NewLeaseBuild(uc, LeaseOptions{Wait: time.Second}).ServeHTTP(rec, leaseRequest(t, tt.body))
			if diff := cmp.Diff(jsonResponse(t, http.StatusBadRequest, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLeaseLongPollReturns204(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		uc := buildLeaserFunc(func(context.Context, string, time.Time) (*usecase.Assignment, error) {
			calls.Add(1)
			return nil, nil
		})
		rec := httptest.NewRecorder()
		start := time.Now()
		NewLeaseBuild(uc, LeaseOptions{Wait: 25 * time.Second}).ServeHTTP(rec, leaseRequest(t, `{"workerId":"w1"}`))

		if rec.Code != http.StatusNoContent {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusNoContent)
		}
		if elapsed := time.Since(start); elapsed != 25*time.Second {
			t.Errorf("returned after %v, want the 25s wait", elapsed)
		}
		if calls.Load() < 50 {
			t.Errorf("Execute() calls = %d, want at least 50 polls", calls.Load())
		}
	})
}

func TestLeaseReturnsAssignmentWhenItAppears(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		id := uuid.New()
		var calls atomic.Int32
		uc := buildLeaserFunc(func(context.Context, string, time.Time) (*usecase.Assignment, error) {
			if calls.Add(1) < 3 {
				return nil, nil
			}
			return &usecase.Assignment{BuildID: id, Project: pipeline.Source{Name: "core"}}, nil
		})
		rec := httptest.NewRecorder()
		start := time.Now()
		NewLeaseBuild(uc, LeaseOptions{Wait: 25 * time.Second}).ServeHTTP(rec, leaseRequest(t, `{"workerId":"w1"}`))

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
		}
		if calls.Load() != 3 {
			t.Errorf("Execute() calls = %d, want 3", calls.Load())
		}
		if elapsed := time.Since(start); elapsed != 2*defaultLeasePollInterval {
			t.Errorf("returned after %v, want %v", elapsed, 2*defaultLeasePollInterval)
		}
	})
}

func TestLeaseStopsWhenRequestContextIsDone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var calls atomic.Int32
		uc := buildLeaserFunc(func(context.Context, string, time.Time) (*usecase.Assignment, error) {
			if calls.Add(1) == 2 {
				cancel()
			}
			return nil, nil
		})
		req := leaseRequest(t, `{"workerId":"w1"}`).WithContext(ctx)
		rec := httptest.NewRecorder()
		start := time.Now()
		NewLeaseBuild(uc, LeaseOptions{Wait: 25 * time.Second}).ServeHTTP(rec, req)

		if elapsed := time.Since(start); elapsed != defaultLeasePollInterval {
			t.Errorf("ServeHTTP returned after %v, want %v right after the request context was cancelled", elapsed, defaultLeasePollInterval)
		}
	})
}
