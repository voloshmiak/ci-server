package http

import (
	"context"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type projectCreator interface {
	Execute(ctx context.Context, in usecase.NewProject) (usecase.ProjectView, error)
}

type CreateProject struct {
	uc projectCreator
}

func NewCreateProject(uc projectCreator) *CreateProject {
	return &CreateProject{uc: uc}
}

type createProjectBody struct {
	Name      string `json:"name"`
	RepoURL   string `json:"repoUrl"`
	Branch    string `json:"branch"`
	ProductID string `json:"productId"`
}

// @Summary     Create project
// @Tags        Projects
// @Accept      json
// @Produce     json
// @Param       request  body      createProjectBody  true  "New project"
// @Success     201      {object}  projectResponse
// @Failure     400      {object}  errorResponse
// @Failure     404      {object}  errorResponse
// @Failure     409      {object}  errorResponse
// @Failure     413      {object}  errorResponse
// @Failure     500      {object}  errorResponse
// @Router      /projects [post]
func (c *CreateProject) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, err := readJSON[createProjectBody](rw, r)
	if err != nil {
		writeInvalidBody(rw, r, err)
		return
	}
	in := usecase.NewProject{Name: body.Name, RepoURL: body.RepoURL, Branch: body.Branch}
	if body.ProductID != "" {
		productID, err := uuid.Parse(body.ProductID)
		if err != nil {
			writeError(rw, r, http.StatusBadRequest, msgInvalidProductID)
			return
		}
		in.ProductID = &productID
	}
	view, err := c.uc.Execute(r.Context(), in)
	if err != nil {
		writeDomainError(rw, r, err, msgProductNotFound)
		return
	}
	writeJSON(rw, r, http.StatusCreated, toProjectResponse(view))
}

func (c *CreateProject) Route() Route {
	return Route{Pattern: "POST /projects", Handler: c, Timeout: defaultRouteTimeout}
}
