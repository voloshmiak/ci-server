package schedulerclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/google/go-cmp/cmp"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type recordedRequest struct {
	Method string
	Path   string
	Body   any
}

func newTestClient(t *testing.T, status int, respBody string, got *recordedRequest) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body any
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Errorf("request body %q is not JSON: %v", raw, err)
			}
		}
		*got = recordedRequest{Method: r.Method, Path: r.URL.Path, Body: body}
		if respBody != "" {
			rw.Header().Set("Content-Type", "application/json")
		}
		rw.WriteHeader(status)
		_, _ = rw.Write([]byte(respBody))
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL+"/", srv.Client())
}

func TestClientTrigger(t *testing.T) {
	projectID := uuid.New()
	runID := uuid.New()
	var got recordedRequest
	c := newTestClient(t, http.StatusAccepted, `{"runId":"`+runID.String()+`"}`, &got)

	id, err := c.Trigger(t.Context(), projectID, "manual")
	if err != nil {
		t.Fatalf("Trigger() error = %v", err)
	}
	if id != runID {
		t.Errorf("Trigger() = %v, want %v", id, runID)
	}
	want := recordedRequest{
		Method: http.MethodPost,
		Path:   "/api/internal/v1/runs",
		Body:   map[string]any{"projectId": projectID.String(), "cause": "manual"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("request mismatch (-want +got):\n%s", diff)
	}
}

func TestClientTriggerErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr error
		wantMsg string
	}{
		{name: "not found", status: http.StatusNotFound, body: `{"error":"project not found"}`, wantErr: project.ErrNotFound},
		{name: "already active", status: http.StatusConflict, body: `{"error":"project already has an active build"}`, wantErr: usecase.ErrAlreadyActive},
		{name: "server error", status: http.StatusInternalServerError, body: `{"error":"internal server error"}`, wantMsg: "500"},
		{name: "plain text error", status: http.StatusBadGateway, body: "bad gateway", wantMsg: "bad gateway"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got recordedRequest
			c := newTestClient(t, tt.status, tt.body, &got)
			_, err := c.Trigger(t.Context(), uuid.New(), "manual")
			if err == nil {
				t.Fatal("Trigger() error = nil, want error")
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("Trigger() error = %v, want %v", err, tt.wantErr)
			}
			if tt.wantMsg != "" && !strings.Contains(err.Error(), tt.wantMsg) {
				t.Errorf("Trigger() error = %q, want it to contain %q", err, tt.wantMsg)
			}
		})
	}
}

func TestClientLease(t *testing.T) {
	buildID := uuid.New()
	body := `{"buildId":"` + buildID.String() + `","project":{"name":"api","repoUrl":"/repos/api","branch":"main","commit":"abc"},"deps":[{"name":"core","repoUrl":"/repos/core","commit":"def"}]}`
	tests := []struct {
		name   string
		status int
		body   string
		want   *usecase.Assignment
	}{
		{
			name:   "assignment",
			status: http.StatusOK,
			body:   body,
			want: &usecase.Assignment{
				BuildID: buildID,
				Project: pipeline.Source{Name: "api", RepoURL: "/repos/api", Branch: "main", Commit: "abc"},
				Deps:    []pipeline.Source{{Name: "core", RepoURL: "/repos/core", Commit: "def"}},
			},
		},
		{name: "no content", status: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got recordedRequest
			c := newTestClient(t, tt.status, tt.body, &got)
			assignment, err := c.Lease(t.Context(), "w1")
			if err != nil {
				t.Fatalf("Lease() error = %v", err)
			}
			if diff := cmp.Diff(tt.want, assignment); diff != "" {
				t.Errorf("Lease() mismatch (-want +got):\n%s", diff)
			}
			want := recordedRequest{Method: http.MethodPost, Path: "/api/internal/v1/lease", Body: map[string]any{"workerId": "w1"}}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("request mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestClientLeaseServerError(t *testing.T) {
	var got recordedRequest
	c := newTestClient(t, http.StatusInternalServerError, `{"error":"internal server error"}`, &got)
	_, err := c.Lease(t.Context(), "w1")
	if err == nil || !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), "internal server error") {
		t.Errorf("Lease() error = %v, want status and server text", err)
	}
}

func TestClientMaps409ToLeaseLost(t *testing.T) {
	buildID := uuid.New()
	calls := map[string]func(*Client) error{
		"heartbeat": func(c *Client) error {
			return c.Heartbeat(t.Context(), usecase.BuildReport{BuildID: buildID, WorkerID: "w1"})
		},
		"append log": func(c *Client) error {
			return c.AppendLog(t.Context(), usecase.LogInput{BuildID: buildID, WorkerID: "w1", Seq: 1, Text: "x"})
		},
		"report step": func(c *Client) error {
			return c.ReportStep(t.Context(), usecase.StepInput{BuildID: buildID, WorkerID: "w1", Step: build.Step{Name: "test"}})
		},
		"finish": func(c *Client) error {
			return c.Finish(t.Context(), usecase.FinishInput{BuildID: buildID, WorkerID: "w1", Success: true})
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			var got recordedRequest
			c := newTestClient(t, http.StatusConflict, `{"error":"build lease lost"}`, &got)
			if err := call(c); !errors.Is(err, build.ErrLeaseLost) {
				t.Errorf("error = %v, want %v", err, build.ErrLeaseLost)
			}
		})
	}
}

func TestClientMaps404ToBuildNotFound(t *testing.T) {
	var got recordedRequest
	c := newTestClient(t, http.StatusNotFound, `{"error":"build not found"}`, &got)
	err := c.Heartbeat(t.Context(), usecase.BuildReport{BuildID: uuid.New(), WorkerID: "w1"})
	if !errors.Is(err, build.ErrNotFound) {
		t.Errorf("Heartbeat() error = %v, want %v", err, build.ErrNotFound)
	}
}

func TestClientBuildReportRequests(t *testing.T) {
	buildID := uuid.New()
	started := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		call func(*Client) error
		want recordedRequest
	}{
		{
			name: "heartbeat",
			call: func(c *Client) error {
				return c.Heartbeat(t.Context(), usecase.BuildReport{BuildID: buildID, WorkerID: "w1"})
			},
			want: recordedRequest{Method: http.MethodPost, Path: "/api/internal/v1/builds/" + buildID.String() + "/heartbeat", Body: map[string]any{"workerId": "w1"}},
		},
		{
			name: "append log",
			call: func(c *Client) error {
				return c.AppendLog(t.Context(), usecase.LogInput{BuildID: buildID, WorkerID: "w1", Seq: 2, Text: "hello"})
			},
			want: recordedRequest{Method: http.MethodPost, Path: "/api/internal/v1/builds/" + buildID.String() + "/logs", Body: map[string]any{"workerId": "w1", "seq": float64(2), "text": "hello"}},
		},
		{
			name: "report step",
			call: func(c *Client) error {
				step := build.Step{Name: "test", Status: "success", StartedAt: started, Duration: 1500 * time.Millisecond}
				return c.ReportStep(t.Context(), usecase.StepInput{BuildID: buildID, WorkerID: "w1", Step: step})
			},
			want: recordedRequest{Method: http.MethodPost, Path: "/api/internal/v1/builds/" + buildID.String() + "/steps", Body: map[string]any{
				"workerId": "w1", "name": "test", "status": "success", "startedAt": "2026-11-29T10:00:00Z", "durationMs": float64(1500),
			}},
		},
		{
			name: "finish",
			call: func(c *Client) error {
				return c.Finish(t.Context(), usecase.FinishInput{BuildID: buildID, WorkerID: "w1", Success: false, Reason: "boom"})
			},
			want: recordedRequest{Method: http.MethodPost, Path: "/api/internal/v1/builds/" + buildID.String() + "/finish", Body: map[string]any{"workerId": "w1", "success": false, "reason": "boom"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got recordedRequest
			c := newTestClient(t, http.StatusNoContent, "", &got)
			if err := tt.call(c); err != nil {
				t.Fatalf("call error = %v", err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("request mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestClientHonoursContext(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	c := New(srv.URL, srv.Client())
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Lease(ctx, "w1"); err == nil {
		t.Error("Lease() error = nil, want context error")
	}
}
