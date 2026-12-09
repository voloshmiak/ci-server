package http

import (
	"context"
	"net/http"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type buildFinisher interface {
	Execute(ctx context.Context, in usecase.FinishInput) error
}

type FinishBuild struct {
	uc buildFinisher
}

func NewFinishBuild(uc buildFinisher) *FinishBuild {
	return &FinishBuild{uc: uc}
}

type finishBuildBody struct {
	WorkerID string `json:"workerId"`
	Success  bool   `json:"success"`
	Reason   string `json:"reason"`
}

func (b finishBuildBody) worker() string { return b.WorkerID }

// @Summary     Finish build
// @Tags        Scheduler
// @Accept      json
// @Param       id       path  string           true  "Build ID"
// @Param       request  body  finishBuildBody  true  "Build outcome"
// @Success     204
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     409  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /internal/v1/builds/{id}/finish [post]
func (f *FinishBuild) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, body, ok := readBuildReport[finishBuildBody](rw, r)
	if !ok {
		return
	}
	in := usecase.FinishInput{BuildID: id, WorkerID: body.WorkerID, Success: body.Success, Reason: body.Reason}
	if err := f.uc.Execute(r.Context(), in); err != nil {
		writeBuildError(rw, r, err)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func (f *FinishBuild) Route() Route {
	return Route{
		Pattern: "POST /internal/v1/builds/{id}/finish",
		Handler: f,
		Timeout: defaultRouteTimeout,
	}
}
