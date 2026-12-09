package http

import (
	"context"
	"net/http"
	"time"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

type stepReporter interface {
	Execute(ctx context.Context, in usecase.StepInput) error
}

type ReportStep struct {
	uc stepReporter
}

func NewReportStep(uc stepReporter) *ReportStep {
	return &ReportStep{uc: uc}
}

type reportStepBody struct {
	WorkerID   string    `json:"workerId"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	StartedAt  time.Time `json:"startedAt"`
	DurationMs int64     `json:"durationMs"`
}

func (b reportStepBody) worker() string { return b.WorkerID }

// @Summary     Report build step
// @Tags        Scheduler
// @Accept      json
// @Param       id       path  string          true  "Build ID"
// @Param       request  body  reportStepBody  true  "Step result"
// @Success     204
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     409  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /internal/v1/builds/{id}/steps [post]
func (s *ReportStep) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, body, ok := readBuildReport[reportStepBody](rw, r)
	if !ok {
		return
	}
	in := usecase.StepInput{
		BuildID:  id,
		WorkerID: body.WorkerID,
		Step: build.Step{
			Name:      body.Name,
			Status:    body.Status,
			StartedAt: body.StartedAt,
			Duration:  time.Duration(body.DurationMs) * time.Millisecond,
		},
	}
	if err := s.uc.Execute(r.Context(), in); err != nil {
		writeBuildError(rw, r, err)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func (s *ReportStep) Route() Route {
	return Route{
		Pattern: "POST /internal/v1/builds/{id}/steps",
		Handler: s,
		Timeout: defaultRouteTimeout,
	}
}
