package http

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const (
	msgInvalidProjectID = "invalid project id"
	msgProjectNotFound  = "project not found"
	msgRunActive        = "project already has an active build"
)

type runCreator interface {
	Execute(ctx context.Context, req usecase.RunRequest) (uuid.UUID, error)
}

type CreateRun struct {
	uc runCreator
}

func NewCreateRun(uc runCreator) *CreateRun {
	return &CreateRun{uc: uc}
}

type createRunBody struct {
	ProjectID string `json:"projectId"`
	Cause     string `json:"cause"`
}

type createRunResponse struct {
	RunID uuid.UUID `json:"runId"`
}

// @Summary     Create run
// @Tags        Scheduler
// @Accept      json
// @Produce     json
// @Param       request  body      createRunBody  true  "Project to build"
// @Success     202      {object}  createRunResponse
// @Failure     400      {object}  errorResponse
// @Failure     404      {object}  errorResponse
// @Failure     409      {object}  errorResponse
// @Failure     413      {object}  errorResponse
// @Failure     500      {object}  errorResponse
// @Router      /internal/v1/runs [post]
func (c *CreateRun) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, err := readJSON[createRunBody](rw, r)
	if err != nil {
		writeInvalidBody(rw, r, err)
		return
	}
	projectID, err := uuid.Parse(body.ProjectID)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidProjectID)
		return
	}
	cause := body.Cause
	if cause == "" {
		cause = build.CauseManual
	}

	runID, err := c.uc.Execute(r.Context(), usecase.RunRequest{ProjectID: projectID, Cause: cause})
	if err != nil {
		if errors.Is(err, project.ErrNotFound) {
			writeError(rw, r, http.StatusNotFound, msgProjectNotFound)
			return
		}
		if errors.Is(err, usecase.ErrAlreadyActive) {
			writeError(rw, r, http.StatusConflict, msgRunActive)
			return
		}
		writeInternalError(rw, r, err)
		return
	}
	writeJSON(rw, r, http.StatusAccepted, createRunResponse{RunID: runID})
}

func (c *CreateRun) Route() Route {
	return Route{
		Pattern: "POST /internal/v1/runs",
		Handler: c,
		Timeout: workerRouteTimeout,
	}
}
