package http

import (
	"context"
	"net/http"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type logAppender interface {
	Execute(ctx context.Context, in usecase.LogInput) error
}

type AppendLog struct {
	uc logAppender
}

func NewAppendLog(uc logAppender) *AppendLog {
	return &AppendLog{uc: uc}
}

type appendLogBody struct {
	WorkerID string `json:"workerId"`
	Seq      int    `json:"seq"`
	Text     string `json:"text"`
}

func (b appendLogBody) worker() string { return b.WorkerID }

// @Summary     Append build log chunk
// @Tags        Scheduler
// @Accept      json
// @Param       id       path  string         true  "Build ID"
// @Param       request  body  appendLogBody  true  "Log chunk"
// @Success     204
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     409  {object}  errorResponse
// @Failure     413  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /internal/v1/builds/{id}/logs [post]
func (a *AppendLog) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, body, ok := readBuildReport[appendLogBody](rw, r)
	if !ok {
		return
	}
	in := usecase.LogInput{BuildID: id, WorkerID: body.WorkerID, Seq: body.Seq, Text: body.Text}
	if err := a.uc.Execute(r.Context(), in); err != nil {
		writeBuildError(rw, r, err)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func (a *AppendLog) Route() Route {
	return Route{
		Pattern: "POST /internal/v1/builds/{id}/logs",
		Handler: a,
		Timeout: defaultRouteTimeout,
	}
}
