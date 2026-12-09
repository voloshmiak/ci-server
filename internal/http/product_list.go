package http

import (
	"context"
	"net/http"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type productLister interface {
	Execute(ctx context.Context) ([]usecase.ProductView, error)
}

type ListProducts struct {
	uc productLister
}

func NewListProducts(uc productLister) *ListProducts {
	return &ListProducts{uc: uc}
}

// @Summary     List products with summary status
// @Tags        Products
// @Produce     json
// @Success     200  {array}   productResponse
// @Failure     500  {object}  errorResponse
// @Router      /products [get]
func (l *ListProducts) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	views, err := l.uc.Execute(r.Context())
	if err != nil {
		writeInternalError(rw, r, err)
		return
	}
	out := make([]productResponse, 0, len(views))
	for _, v := range views {
		out = append(out, toProductResponse(v))
	}
	writeJSON(rw, r, http.StatusOK, out)
}

func (l *ListProducts) Route() Route {
	return Route{Pattern: "GET /products", Handler: l, Timeout: defaultRouteTimeout}
}
