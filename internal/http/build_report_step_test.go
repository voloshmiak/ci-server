package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type stepReporterFunc func(context.Context, usecase.StepInput) error

func (f stepReporterFunc) Execute(ctx context.Context, in usecase.StepInput) error {
	if f == nil {
		return nil
	}
	return f(ctx, in)
}

func TestReportStepServeHTTP(t *testing.T) {
	id := uuid.New()
	started := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	for _, tt := range buildReportCases(http.StatusNoContent) {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"workerId":"w1","name":"test","status":"passed","startedAt":"2026-11-29T12:00:00Z","durationMs":1500}`
			req := newBuildRequest(t, id.String(), body)
			var calls int
			uc := stepReporterFunc(func(ctx context.Context, got usecase.StepInput) error {
				calls++
				if ctx != req.Context() {
					t.Errorf("Execute() got context %v, want request context", ctx)
				}
				want := usecase.StepInput{BuildID: id, WorkerID: "w1", Step: build.Step{Name: "test", Status: "passed", StartedAt: started, Duration: 1500 * time.Millisecond}}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Errorf("Execute() input mismatch (-want +got):\n%s", diff)
				}
				return tt.ucErr
			})
			rec := httptest.NewRecorder()
			NewReportStep(uc).ServeHTTP(rec, req)
			if calls != 1 {
				t.Errorf("Execute() calls = %d, want 1", calls)
			}
			if diff := cmp.Diff(jsonResponse(t, tt.wantStatus, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("ReportStep.ServeHTTP() response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
