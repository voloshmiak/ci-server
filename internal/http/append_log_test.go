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

type logAppenderFunc func(context.Context, usecase.LogInput) error

func (f logAppenderFunc) Execute(ctx context.Context, in usecase.LogInput) error {
	if f == nil {
		return nil
	}
	return f(ctx, in)
}

func TestAppendLogServeHTTP(t *testing.T) {
	id := uuid.New()
	for _, tt := range buildReportCases(http.StatusNoContent) {
		t.Run(tt.name, func(t *testing.T) {
			req := newBuildRequest(t, id.String(), `{"workerId":"w1","seq":3,"text":"hello\n"}`)
			var calls int
			uc := logAppenderFunc(func(ctx context.Context, got usecase.LogInput) error {
				calls++
				if ctx != req.Context() {
					t.Errorf("Execute() got context %v, want request context", ctx)
				}
				want := usecase.LogInput{BuildID: id, WorkerID: "w1", Seq: 3, Text: "hello\n"}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Errorf("Execute() input mismatch (-want +got):\n%s", diff)
				}
				return tt.ucErr
			})
			rec := httptest.NewRecorder()
			NewAppendLog(uc).ServeHTTP(rec, req)
			if calls != 1 {
				t.Errorf("Execute() calls = %d, want 1", calls)
			}
			if diff := cmp.Diff(jsonResponse(t, tt.wantStatus, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("AppendLog.ServeHTTP() response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
