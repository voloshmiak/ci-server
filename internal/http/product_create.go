package http

import (
	"context"
	"errors"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/project"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const msgProductNameTaken = "product name already exists"

type productCreator interface {
	Execute(ctx context.Context, in usecase.NewProduct) (usecase.ProductView, error)
}

type CreateProduct struct {
	uc productCreator
}

func NewCreateProduct(uc productCreator) *CreateProduct {
	return &CreateProduct{uc: uc}
}

type createProductBody struct {
	Name string `json:"name"`
}

type productResponse struct {
	ID     uuid.UUID `json:"id" swaggertype:"string" format:"uuid"`
	Name   string    `json:"name"`
	Status string    `json:"status,omitempty"`
}

func toProductResponse(v usecase.ProductView) productResponse {
	return productResponse{ID: v.ID, Name: v.Name, Status: string(v.Status)}
}

// @Summary     Create product
// @Tags        Products
// @Accept      json
// @Produce     json
// @Param       request  body      createProductBody  true  "New product"
// @Success     201      {object}  productResponse
// @Failure     400      {object}  errorResponse
// @Failure     409      {object}  errorResponse
// @Failure     413      {object}  errorResponse
// @Failure     500      {object}  errorResponse
// @Router      /products [post]
func (c *CreateProduct) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, err := readJSON[createProductBody](rw, r)
	if err != nil {
		writeInvalidBody(rw, r, err)
		return
	}
	view, err := c.uc.Execute(r.Context(), usecase.NewProduct{Name: body.Name})
	if err != nil {
		writeProductError(rw, r, err)
		return
	}
	writeJSON(rw, r, http.StatusCreated, toProductResponse(view))
}

func writeProductError(rw http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, project.ErrValidation):
		writeError(rw, r, http.StatusBadRequest, validationMessage(err, projectFields))
	case errors.Is(err, project.ErrNameTaken):
		writeError(rw, r, http.StatusConflict, msgProductNameTaken)
	default:
		writeInternalError(rw, r, err)
	}
}

func (c *CreateProduct) Route() Route {
	return Route{Pattern: "POST /products", Handler: c, Timeout: defaultRouteTimeout}
}
