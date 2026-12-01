package http

import (
	"context"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type projectFetcher interface {
	Execute(ctx context.Context, id uuid.UUID) (usecase.ProjectView, []usecase.BuildView, error)
}

type FetchProject struct {
	uc projectFetcher
}

func NewFetchProject(uc projectFetcher) *FetchProject {
	return &FetchProject{uc: uc}
}

type projectResponse struct {
	ID             uuid.UUID   `json:"id" swaggertype:"string" format:"uuid"`
	Name           string      `json:"name"`
	RepoURL        string      `json:"repoUrl"`
	Branch         string      `json:"branch"`
	ProductID      *uuid.UUID  `json:"productId" swaggertype:"string" format:"uuid"`
	DependsOn      []uuid.UUID `json:"dependsOn" swaggertype:"array,string"`
	Status         string      `json:"status,omitempty"`
	Weather        string      `json:"weather,omitempty"`
	SuccessRate    float64     `json:"successRate"`
	SuccessCount   int         `json:"successCount"`
	FailedCount    int         `json:"failedCount"`
	MeanDurationMs int64       `json:"meanDurationMs"`
	LastPollError  string      `json:"lastPollError"`
}

type projectDetailResponse struct {
	projectResponse
	Builds []buildResponse `json:"builds"`
}

func toProjectResponse(v usecase.ProjectView) projectResponse {
	deps := v.DependsOn
	if deps == nil {
		deps = []uuid.UUID{}
	}
	return projectResponse{
		ID:             v.ID,
		Name:           v.Name,
		RepoURL:        v.RepoURL,
		Branch:         v.Branch,
		ProductID:      v.ProductID,
		DependsOn:      deps,
		Status:         string(v.Status),
		Weather:        string(v.Weather),
		SuccessRate:    v.SuccessRate,
		SuccessCount:   v.Success,
		FailedCount:    v.Failed,
		MeanDurationMs: v.MeanDuration.Milliseconds(),
		LastPollError:  v.LastPollError,
	}
}

// @Summary     Fetch project with build history
// @Tags        Projects
// @Produce     json
// @Param       id   path      string  true  "Project ID"
// @Success     200  {object}  projectDetailResponse
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /projects/{id} [get]
func (f *FetchProject) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidProjectID)
		return
	}
	view, builds, err := f.uc.Execute(r.Context(), id)
	if err != nil {
		writeDomainError(rw, r, err, msgProjectNotFound)
		return
	}
	out := projectDetailResponse{projectResponse: toProjectResponse(view), Builds: make([]buildResponse, 0, len(builds))}
	for _, b := range builds {
		out.Builds = append(out.Builds, toBuildResponse(b))
	}
	writeJSON(rw, r, http.StatusOK, out)
}

func (f *FetchProject) Route() Route {
	return Route{Pattern: "GET /projects/{id}", Handler: f, Timeout: defaultRouteTimeout}
}
