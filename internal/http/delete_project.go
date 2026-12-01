package http

import (
	"context"
	"net/http"
	"uuid"
)

type projectDeleter interface {
	Execute(ctx context.Context, id uuid.UUID) error
}

type DeleteProject struct {
	uc projectDeleter
}

func NewDeleteProject(uc projectDeleter) *DeleteProject {
	return &DeleteProject{uc: uc}
}

// @Summary     Delete project
// @Tags        Projects
// @Param       id   path  string  true  "Project ID"
// @Success     204
// @Failure     400  {object}  errorResponse
// @Failure     404  {object}  errorResponse
// @Failure     409  {object}  errorResponse
// @Failure     500  {object}  errorResponse
// @Router      /projects/{id} [delete]
func (d *DeleteProject) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, err := idFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidProjectID)
		return
	}
	if err = d.uc.Execute(r.Context(), id); err != nil {
		writeDomainError(rw, r, err, msgProjectNotFound)
		return
	}
	rw.WriteHeader(http.StatusNoContent)
}

func (d *DeleteProject) Route() Route {
	return Route{Pattern: "DELETE /projects/{id}", Handler: d, Timeout: defaultRouteTimeout}
}
