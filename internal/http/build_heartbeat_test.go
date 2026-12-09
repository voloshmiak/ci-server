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

type heartbeaterFunc func(context.Context, usecase.BuildReport) error

func (f heartbeaterFunc) Execute(ctx context.Context, r usecase.BuildReport) error {
	if f == nil {
		return nil
	}
	return f(ctx, r)
}

func TestHeartbeatServeHTTP(t *testing.T) {
	id := uuid.New()
	for _, tt := range buildReportCases(http.StatusNoContent) {
		t.Run(tt.name, func(t *testing.T) {
			req := newBuildRequest(t, id.String(), `{"workerId":"w1"}`)
			var calls int
			uc := heartbeaterFunc(func(ctx context.Context, got usecase.BuildReport) error {
				calls++
				if ctx != req.Context() {
					t.Errorf("Execute() got context %v, want request context", ctx)
				}
				if diff := cmp.Diff(usecase.BuildReport{BuildID: id, WorkerID: "w1"}, got); diff != "" {
					t.Errorf("Execute() report mismatch (-want +got):\n%s", diff)
				}
				return tt.ucErr
			})
			rec := httptest.NewRecorder()
			NewHeartbeat(uc).ServeHTTP(rec, req)
			if calls != 1 {
				t.Errorf("Execute() calls = %d, want 1", calls)
			}
			if diff := cmp.Diff(jsonResponse(t, tt.wantStatus, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("Heartbeat.ServeHTTP() response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
