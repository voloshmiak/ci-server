package http

import (
	"context"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

const msgInvalidDependencyID = "dependsOn: invalid project id"

type dependencySetter interface {
	Execute(ctx context.Context, change usecase.DependencyChange) (usecase.ProjectView, error)
}

type SetDependencies struct {
	uc dependencySetter
}

func NewSetDependencies(uc dependencySetter) *SetDependencies {
	return &SetDependencies{uc: uc}
}

type setDependenciesBody struct {
	DependsOn []string `json:"dependsOn"`
}

// @Summary     Set project dependencies
// @Tags        Projects
// @Accept      json
// @Produce     json
// @Param       id       path      string               true  "Project ID"
// @Param       request  body      setDependenciesBody  true  "Upstream projects"
// @Success     200      {object}  projectResponse
// @Failure     400      {object}  errorResponse
// @Failure     404      {object}  errorResponse
// @Failure     409      {object}  errorResponse
// @Failure     413      {object}  errorResponse
// @Failure     500      {object}  errorResponse
// @Router      /projects/{id}/dependencies [put]
func (s *SetDependencies) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidProjectID)
		return
	}
	body, err := readJSON[setDependenciesBody](rw, r)
	if err != nil {
		writeInvalidBody(rw, r, err)
		return
	}
	deps := make([]uuid.UUID, 0, len(body.DependsOn))
	for _, raw := range body.DependsOn {
		dep, err := uuid.Parse(raw)
		if err != nil {
			writeError(rw, r, http.StatusBadRequest, msgInvalidDependencyID)
			return
		}
		deps = append(deps, dep)
	}
	view, err := s.uc.Execute(r.Context(), usecase.DependencyChange{ProjectID: id, DependsOn: deps})
	if err != nil {
		writeDomainError(rw, r, err, msgProjectNotFound)
		return
	}
	writeJSON(rw, r, http.StatusOK, toProjectResponse(view))
}

func (s *SetDependencies) Route() Route {
	return Route{Pattern: "PUT /projects/{id}/dependencies", Handler: s, Timeout: defaultRouteTimeout}
}
