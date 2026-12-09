package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type runCreatorFunc func(context.Context, usecase.RunRequest) (uuid.UUID, error)

func (f runCreatorFunc) Execute(ctx context.Context, req usecase.RunRequest) (uuid.UUID, error) {
	return f(ctx, req)
}

func TestCreateRunServeHTTP(t *testing.T) {
	projectID := uuid.New()
	runID := uuid.New()
	tests := []controllerTestCase{
		{name: "success", wantStatus: http.StatusAccepted, wantBody: `{"runId":"` + runID.String() + `"}`},
		{name: "project not found", ucErr: project.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: `{"error":"project not found"}`},
		{name: "already active", ucErr: usecase.ErrAlreadyActive, wantStatus: http.StatusConflict, wantBody: `{"error":"project already has an active build"}`},
		{name: "unexpected error", ucErr: errors.New("private database details"), wantStatus: http.StatusInternalServerError, wantBody: `{"error":"internal server error"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.NewReader(`{"projectId":"` + projectID.String() + `","cause":"manual"}`)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/v1/runs", body)
			var calls int
			uc := runCreatorFunc(func(ctx context.Context, got usecase.RunRequest) (uuid.UUID, error) {
				calls++
				if ctx != req.Context() {
					t.Errorf("Execute() got context %v, want request context", ctx)
				}
				if diff := cmp.Diff(usecase.RunRequest{ProjectID: projectID, Cause: "manual"}, got); diff != "" {
					t.Errorf("Execute() request mismatch (-want +got):\n%s", diff)
				}
				return runID, tt.ucErr
			})
			rec := httptest.NewRecorder()
			NewCreateRun(uc).ServeHTTP(rec, req)
			if calls != 1 {
				t.Errorf("Execute() calls = %d, want 1", calls)
			}
			if diff := cmp.Diff(jsonResponse(t, tt.wantStatus, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("CreateRun.ServeHTTP() response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestCreateRunRejectsBadInput(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantBody string
	}{
		{name: "malformed body", body: `{`, wantBody: `{"error":"invalid request body"}`},
		{name: "invalid project id", body: `{"projectId":"nope","cause":"manual"}`, wantBody: `{"error":"invalid project id"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := runCreatorFunc(func(context.Context, usecase.RunRequest) (uuid.UUID, error) {
				t.Error("Execute() called, want no call")
				return uuid.UUID{}, nil
			})
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/internal/v1/runs", strings.NewReader(tt.body))
			rec := httptest.NewRecorder()
			NewCreateRun(uc).ServeHTTP(rec, req)
			if diff := cmp.Diff(jsonResponse(t, http.StatusBadRequest, tt.wantBody), responseOf(t, rec)); diff != "" {
				t.Errorf("response mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
