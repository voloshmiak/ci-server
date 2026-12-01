package http

import (
	"context"
	"net/http"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type buildFetcher interface {
	Execute(ctx context.Context, id uuid.UUID) (usecase.BuildView, error)
}

type FetchBuild struct {
	uc buildFetcher
}

func NewFetchBuild(uc buildFetcher) *FetchBuild {
	return &FetchBuild{uc: uc}
}

type stepResponse struct {
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"startedAt"`
	DurationMs int64     `json:"durationMs"`
}

type buildResponse struct {
	ID          uuid.UUID      `json:"id" swaggertype:"string" format:"uuid"`
	RunID       uuid.UUID      `json:"runId" swaggertype:"string" format:"uuid"`
	ProjectID   uuid.UUID      `json:"projectId" swaggertype:"string" format:"uuid"`
	ProjectName string         `json:"projectName"`
	Commit      string         `json:"commit"`
	Reason      string         `json:"reason"`
	Cause       string         `json:"cause"`
	Status      string         `json:"status"`
	QueuedAt    time.Time      `json:"queuedAt"`
	StartedAt   *time.Time     `json:"startedAt,omitempty"`
	FinishedAt  *time.Time     `json:"finishedAt,omitempty"`
	Steps       []stepResponse `json:"steps"`
}

func toBuildResponse(v usecase.BuildView) buildResponse {
	steps := make([]stepResponse, 0, len(v.Steps))
	for _, s := range v.Steps {
		steps = append(steps, stepResponse{Name: s.Name, Status: s.Status, StartedAt: s.StartedAt, DurationMs: s.Duration.Milliseconds()})
	}
	return buildResponse{
		ID:          v.ID,
		RunID:       v.RunID,
		ProjectID:   v.ProjectID,
		ProjectName: v.ProjectName,
		Commit:      v.Commit,
		Reason:      v.Reason,
		Cause:       v.Cause,
		Status:      string(v.Status),
		QueuedAt:    v.QueuedAt,
		StartedAt:   v.StartedAt,
		FinishedAt:  v.FinishedAt,
		Steps:       steps,
	}
}

// @Summary     Fetch build
// @Tags        Builds
// @Produce     json
// @Param       id   path      string  true  "Build ID"
// @Success     200  {object}  buildResponse
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /builds/{id} [get]
func (f *FetchBuild) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, err := buildIDFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidBuildID)
		return
	}
	view, err := f.uc.Execute(r.Context(), id)
	if err != nil {
		writeDomainError(rw, r, err, msgBuildNotFound)
		return
	}
	writeJSON(rw, r, http.StatusOK, toBuildResponse(view))
}

func (f *FetchBuild) Route() Route {
	return Route{Pattern: "GET /builds/{id}", Handler: f, Timeout: defaultRouteTimeout}
}
