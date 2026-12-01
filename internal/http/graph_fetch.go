package http

import (
	"context"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type graphFetcher interface {
	Execute(ctx context.Context, productID *uuid.UUID) (usecase.GraphView, error)
}

type FetchGraph struct {
	uc graphFetcher
}

func NewFetchGraph(uc graphFetcher) *FetchGraph {
	return &FetchGraph{uc: uc}
}

type edgeResponse struct {
	From uuid.UUID `json:"from" swaggertype:"string" format:"uuid"`
	To   uuid.UUID `json:"to" swaggertype:"string" format:"uuid"`
}

type graphResponse struct {
	Nodes []projectResponse `json:"nodes"`
	Edges []edgeResponse    `json:"edges"`
}

func toGraphResponse(v usecase.GraphView) graphResponse {
	out := graphResponse{Nodes: make([]projectResponse, 0, len(v.Nodes)), Edges: make([]edgeResponse, 0, len(v.Edges))}
	for _, n := range v.Nodes {
		out.Nodes = append(out.Nodes, toProjectResponse(n))
	}
	for _, e := range v.Edges {
		out.Edges = append(out.Edges, edgeResponse{From: e.From, To: e.To})
	}
	return out
}

// @Summary     Fetch dependency graph
// @Tags        Projects
// @Produce     json
// @Param       product  query     string  false  "Product ID"
// @Success     200      {object}  graphResponse
// @Failure     400      {object}  errorResponse
// @Failure     500      {object}  errorResponse
// @Router      /graph [get]
func (f *FetchGraph) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	var productID *uuid.UUID
	if raw := r.URL.Query().Get("product"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(rw, r, http.StatusBadRequest, msgInvalidProductID)
			return
		}
		productID = &id
	}
	view, err := f.uc.Execute(r.Context(), productID)
	if err != nil {
		writeInternalError(rw, r, err)
		return
	}
	writeJSON(rw, r, http.StatusOK, toGraphResponse(view))
}

func (f *FetchGraph) Route() Route {
	return Route{Pattern: "GET /graph", Handler: f, Timeout: defaultRouteTimeout}
}
