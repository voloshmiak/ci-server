package http

import (
	"context"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

type runTrigger interface {
	Trigger(ctx context.Context, projectID uuid.UUID, cause string) (uuid.UUID, error)
}

type TriggerRun struct {
	scheduler runTrigger
}

func NewTriggerRun(scheduler runTrigger) *TriggerRun {
	return &TriggerRun{scheduler: scheduler}
}

// @Summary     Trigger run
// @Tags        Projects
// @Produce     json
// @Param       id   path      string  true  "Project ID"
// @Success     202  {object}  createRunResponse
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     409  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /projects/{id}/runs [post]
func (t *TriggerRun) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidProjectID)
		return
	}
	runID, err := t.scheduler.Trigger(r.Context(), id, build.CauseManual)
	if err != nil {
		writeDomainError(rw, r, err, msgProjectNotFound)
		return
	}
	writeJSON(rw, r, http.StatusAccepted, createRunResponse{RunID: runID})
}

func (t *TriggerRun) Route() Route {
	return Route{Pattern: "POST /projects/{id}/runs", Handler: t, Timeout: triggerRunTimeout}
}
