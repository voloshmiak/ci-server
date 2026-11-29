package http

import (
	"context"
	"net/http"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/pipeline"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const defaultLeasePollInterval = 500 * time.Millisecond

type buildLeaser interface {
	Execute(ctx context.Context, workerID string, now time.Time) (*usecase.Assignment, error)
}

type LeaseOptions struct {
	Wait         time.Duration
	PollInterval time.Duration
}

type LeaseBuild struct {
	uc   buildLeaser
	opts LeaseOptions
}

func NewLeaseBuild(uc buildLeaser, opts LeaseOptions) *LeaseBuild {
	if opts.PollInterval <= 0 {
		opts.PollInterval = defaultLeasePollInterval
	}
	return &LeaseBuild{uc: uc, opts: opts}
}

type leaseBody struct {
	WorkerID string `json:"workerId"`
}

type sourceResponse struct {
	Name    string `json:"name"`
	RepoURL string `json:"repoUrl"`
	Branch  string `json:"branch,omitempty"`
	Commit  string `json:"commit"`
}

type leaseResponse struct {
	BuildID uuid.UUID        `json:"buildId"`
	Project sourceResponse   `json:"project"`
	Deps    []sourceResponse `json:"deps"`
}

func toSourceResponse(s pipeline.Source) sourceResponse {
	return sourceResponse{Name: s.Name, RepoURL: s.RepoURL, Branch: s.Branch, Commit: s.Commit}
}

func toLeaseResponse(a *usecase.Assignment) leaseResponse {
	deps := make([]sourceResponse, 0, len(a.Deps))
	for _, dep := range a.Deps {
		deps = append(deps, toSourceResponse(dep))
	}
	return leaseResponse{BuildID: a.BuildID, Project: toSourceResponse(a.Project), Deps: deps}
}

// @Summary     Lease next build
// @Tags        Scheduler
// @Accept      json
// @Produce     json
// @Param       request  body      leaseBody  true  "Worker asking for work"
// @Success     200      {object}  leaseResponse
// @Success     204
// @Failure     400      {object}  errorResponse
// @Failure     413      {object}  errorResponse
// @Failure     500      {object}  errorResponse
// @Router      /internal/v1/lease [post]
func (l *LeaseBuild) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, err := readJSON[leaseBody](rw, r)
	if err != nil {
		writeInvalidBody(rw, r, err)
		return
	}
	if body.WorkerID == "" {
		writeError(rw, r, http.StatusBadRequest, msgWorkerIDMissing)
		return
	}

	giveUp := time.NewTimer(l.opts.Wait)
	defer giveUp.Stop()
	nextAttempt := time.NewTicker(l.opts.PollInterval)
	defer nextAttempt.Stop()

	for {
		assignment, err := l.uc.Execute(r.Context(), body.WorkerID, time.Now().UTC())
		if err != nil {
			writeInternalError(rw, r, err)
			return
		}
		if assignment != nil {
			writeJSON(rw, r, http.StatusOK, toLeaseResponse(assignment))
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-giveUp.C:
			rw.WriteHeader(http.StatusNoContent)
			return
		case <-nextAttempt.C:
		}
	}
}

func (l *LeaseBuild) Route() Route {
	return Route{
		Pattern: "POST /internal/v1/lease",
		Handler: l,
	}
}
