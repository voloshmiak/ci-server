package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type buildFinisherFunc func(context.Context, usecase.FinishInput) error

func (f buildFinisherFunc) Execute(ctx context.Context, in usecase.FinishInput) error {
	if f == nil {
		return nil
	}
	return f(ctx, in)
}

func TestFinishBuildServeHTTP(t *testing.T) {
	id := uuid.New()
	for _, tt := range buildReportCases(http.StatusNoContent) {
		t.Run(tt.name, func(t *testing.T) {
			req := newBuildRequest(t, id.String(), `{"workerId":"w1","success":false,"reason":"tests failed"}`)
			var calls int
			uc := buildFinisherFunc(func(ctx context.Context, got usecase.FinishInput) error {
				calls++
				if ctx != req.Context() {
					t.Errorf("Execute() got context %v, want request context", ctx)
				}
				want := usecase.FinishInput{BuildID: id, WorkerID: "w1", Success: false, Reason: "tests failed"}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Errorf("Execute() input mismatch (-want +got):\n%s", diff)
				}
				return tt.ucErr
			})
			rec := httptest.NewRecorder()
			NewFinishBuild(uc).ServeHTTP(rec, req)
			if calls != 1 {
				t.Errorf("Execute() calls = %d, want 1", calls)
			}
			if diff := cmp.Diff(jsonResponse(t, tt.wantStatus, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("FinishBuild.ServeHTTP() response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
