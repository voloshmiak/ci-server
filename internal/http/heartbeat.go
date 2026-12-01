package http

import (
	"context"
	"net/http"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type buildHeartbeater interface {
	Execute(ctx context.Context, report usecase.BuildReport) error
}

type Heartbeat struct {
	uc buildHeartbeater
}

func NewHeartbeat(uc buildHeartbeater) *Heartbeat {
	return &Heartbeat{uc: uc}
}

type heartbeatBody struct {
	WorkerID string `json:"workerId"`
}

func (b heartbeatBody) worker() string { return b.WorkerID }

// @Summary     Build heartbeat
// @Tags        Scheduler
// @Accept      json
// @Param       id       path  string         true  "Build ID"
// @Param       request  body  heartbeatBody  true  "Worker holding the lease"
// @Success     204
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     409  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /internal/v1/builds/{id}/heartbeat [post]
func (h *Heartbeat) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, body, ok := readBuildReport[heartbeatBody](rw, r)
	if !ok {
		return
	}
	if err := h.uc.Execute(r.Context(), usecase.BuildReport{BuildID: id, WorkerID: body.WorkerID}); err != nil {
		writeBuildError(rw, r, err)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func (h *Heartbeat) Route() Route {
	return Route{
		Pattern: "POST /internal/v1/builds/{id}/heartbeat",
		Handler: h,
		Timeout: defaultRouteTimeout,
	}
}
