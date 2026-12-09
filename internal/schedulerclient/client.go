package schedulerclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const (
	apiPrefix        = "/api/internal/v1"
	maxErrorBodySize = 4 << 10
)

type statusErrors struct {
	conflict error
	notFound error
}

var (
	runErrors   = statusErrors{conflict: usecase.ErrAlreadyActive, notFound: project.ErrNotFound}
	buildErrors = statusErrors{conflict: build.ErrLeaseLost, notFound: build.ErrNotFound}
)

type Client struct {
	baseURL string
	hc      *http.Client
}

func New(baseURL string, hc *http.Client) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), hc: hc}
}

type runBody struct {
	ProjectID uuid.UUID `json:"projectId"`
	Cause     string    `json:"cause"`
}

type runResponse struct {
	RunID uuid.UUID `json:"runId"`
}

type workerBody struct {
	WorkerID string `json:"workerId"`
}

type logBody struct {
	WorkerID string `json:"workerId"`
	Seq      int    `json:"seq"`
	Text     string `json:"text"`
}

type stepBody struct {
	WorkerID   string    `json:"workerId"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"startedAt"`
	DurationMs int64     `json:"durationMs"`
}

type finishBody struct {
	WorkerID string `json:"workerId"`
	Success  bool   `json:"success"`
	Reason   string `json:"reason"`
}

type sourceBody struct {
	Name    string `json:"name"`
	RepoURL string `json:"repoUrl"`
	Branch  string `json:"branch"`
	Commit  string `json:"commit"`
}

type leaseResponse struct {
	BuildID uuid.UUID    `json:"buildId"`
	Project sourceBody   `json:"project"`
	Deps    []sourceBody `json:"deps"`
}

func (s sourceBody) source() pipeline.Source {
	return pipeline.Source{Name: s.Name, RepoURL: s.RepoURL, Branch: s.Branch, Commit: s.Commit}
}

func (c *Client) Trigger(ctx context.Context, projectID uuid.UUID, cause string) (uuid.UUID, error) {
	var out runResponse
	err := c.post(ctx, "/runs", runBody{ProjectID: projectID, Cause: cause}, &out, runErrors)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("trigger run: %w", err)
	}
	return out.RunID, nil
}

func (c *Client) Lease(ctx context.Context, workerID string) (*usecase.Assignment, error) {
	var out leaseResponse
	resp, err := c.do(ctx, "/lease", workerBody{WorkerID: workerID}, &out, buildErrors)
	if err != nil {
		return nil, fmt.Errorf("lease build: %w", err)
	}
	if resp == http.StatusNoContent {
		return nil, nil
	}
	deps := make([]pipeline.Source, 0, len(out.Deps))
	for _, dep := range out.Deps {
		deps = append(deps, dep.source())
	}
	return &usecase.Assignment{BuildID: out.BuildID, Project: out.Project.source(), Deps: deps}, nil
}

func (c *Client) Heartbeat(ctx context.Context, report usecase.BuildReport) error {
	err := c.post(ctx, buildPath(report.BuildID, "heartbeat"), workerBody{WorkerID: report.WorkerID}, nil, buildErrors)
	if err != nil {
		return fmt.Errorf("send heartbeat: %w", err)
	}
	return nil
}

func (c *Client) AppendLog(ctx context.Context, in usecase.LogInput) error {
	body := logBody{WorkerID: in.WorkerID, Seq: in.Seq, Text: in.Text}
	if err := c.post(ctx, buildPath(in.BuildID, "logs"), body, nil, buildErrors); err != nil {
		return fmt.Errorf("append log: %w", err)
	}
	return nil
}

func (c *Client) ReportStep(ctx context.Context, in usecase.StepInput) error {
	body := stepBody{
		WorkerID:   in.WorkerID,
		Name:       in.Step.Name,
		Status:     in.Step.Status,
		StartedAt:  in.Step.StartedAt,
		DurationMs: in.Step.Duration.Milliseconds(),
	}
	if err := c.post(ctx, buildPath(in.BuildID, "steps"), body, nil, buildErrors); err != nil {
		return fmt.Errorf("report step: %w", err)
	}
	return nil
}

func (c *Client) Finish(ctx context.Context, in usecase.FinishInput) error {
	body := finishBody{WorkerID: in.WorkerID, Success: in.Success, Reason: in.Reason}
	if err := c.post(ctx, buildPath(in.BuildID, "finish"), body, nil, buildErrors); err != nil {
		return fmt.Errorf("finish build: %w", err)
	}
	return nil
}

func buildPath(id uuid.UUID, action string) string {
	return "/builds/" + id.String() + "/" + action
}

func (c *Client) post(ctx context.Context, path string, in, out any, errs statusErrors) error {
	_, err := c.do(ctx, path, in, out, errs)
	return err
}

func (c *Client) do(ctx context.Context, path string, in, out any, errs statusErrors) (int, error) {
	payload, err := json.Marshal(in)
	if err != nil {
		return 0, fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+apiPrefix+path, bytes.NewReader(payload))
	if err != nil {
		return 0, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.hc.Do(req)
	if err != nil {
		return 0, fmt.Errorf("send request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= http.StatusMultipleChoices {
		return resp.StatusCode, statusError(resp, errs)
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err = json.NewDecoder(resp.Body).Decode(out); err != nil {
			return resp.StatusCode, fmt.Errorf("decode response: %w", err)
		}
	}
	return resp.StatusCode, nil
}

func statusError(resp *http.Response, errs statusErrors) error {
	switch {
	case resp.StatusCode == http.StatusConflict && errs.conflict != nil:
		return errs.conflict
	case resp.StatusCode == http.StatusNotFound && errs.notFound != nil:
		return errs.notFound
	}
	return fmt.Errorf("scheduler returned %d: %s", resp.StatusCode, serverText(resp.Body))
}

func serverText(body io.Reader) string {
	raw, _ := io.ReadAll(io.LimitReader(body, maxErrorBodySize))
	var parsed struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err == nil && parsed.Error != "" {
		return parsed.Error
	}
	return strings.TrimSpace(string(raw))
}
