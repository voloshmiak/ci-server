package http

import (
	"context"
	"net/http"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/usecase"
)

type statsFetcher interface {
	Execute(ctx context.Context) (usecase.StatsView, error)
}

type FetchStats struct {
	uc statsFetcher
}

func NewFetchStats(uc statsFetcher) *FetchStats {
	return &FetchStats{uc: uc}
}

type projectStatsResponse struct {
	ID          uuid.UUID `json:"id" swaggertype:"string" format:"uuid"`
	Name        string    `json:"name"`
	Weather     string    `json:"weather"`
	SuccessRate float64   `json:"successRate"`
}

type statsResponse struct {
	Success        int                    `json:"success"`
	Failed         int                    `json:"failed"`
	Rate           float64                `json:"rate"`
	MeanDurationMs int64                  `json:"meanDurationMs"`
	Projects       []projectStatsResponse `json:"projects"`
}

// @Summary     Fetch build statistics
// @Tags        Stats
// @Produce     json
// @Success     200  {object}  statsResponse
// @Failure     500  {object}  errorResponse
// @Router      /stats [get]
func (f *FetchStats) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	view, err := f.uc.Execute(r.Context())
	if err != nil {
		writeInternalError(rw, r, err)
		return
	}
	out := statsResponse{
		Success:        view.Success,
		Failed:         view.Failed,
		Rate:           view.Rate,
		MeanDurationMs: view.MeanDuration.Milliseconds(),
		Projects:       make([]projectStatsResponse, 0, len(view.Projects)),
	}
	for _, p := range view.Projects {
		out.Projects = append(out.Projects, projectStatsResponse{ID: p.ID, Name: p.Name, Weather: string(p.Weather), SuccessRate: p.SuccessRate})
	}
	writeJSON(rw, r, http.StatusOK, out)
}

func (f *FetchStats) Route() Route {
	return Route{Pattern: "GET /stats", Handler: f, Timeout: defaultRouteTimeout}
}
