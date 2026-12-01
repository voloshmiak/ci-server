package http

import (
	"context"
	"net/http"
	"strconv"

	"github.com/voloshmiak/ci-server/internal/build"
	"github.com/voloshmiak/ci-server/internal/usecase"
)

const msgInvalidAfter = "invalid after"

type logReader interface {
	Execute(ctx context.Context, q usecase.LogQuery) ([]build.LogChunk, error)
}

type ReadLog struct {
	uc logReader
}

func NewReadLog(uc logReader) *ReadLog {
	return &ReadLog{uc: uc}
}

type logChunkResponse struct {
	Seq  int    `json:"seq"`
	Text string `json:"text"`
}

func toLogChunkResponses(chunks []build.LogChunk) []logChunkResponse {
	out := make([]logChunkResponse, 0, len(chunks))
	for _, c := range chunks {
		out = append(out, logChunkResponse{Seq: c.Seq, Text: c.Text})
	}
	return out
}

// @Summary     Read build log
// @Tags        Builds
// @Produce     json
// @Param       id     path      string  true   "Build ID"
// @Param       after  query     int     false  "Return chunks with seq greater than this"
// @Success     200    {array}   logChunkResponse
// @Failure     400    {object}  errorResponse
// @Failure     404    {object}  errorResponse
// @Failure     500    {object}  errorResponse
// @Router      /builds/{id}/logs [get]
func (l *ReadLog) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	id, err := buildIDFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidBuildID)
		return
	}
	after := 0
	if raw := r.URL.Query().Get("after"); raw != "" {
		after, err = strconv.Atoi(raw)
		if err != nil {
			writeError(rw, r, http.StatusBadRequest, msgInvalidAfter)
			return
		}
	}
	chunks, err := l.uc.Execute(r.Context(), usecase.LogQuery{BuildID: id, AfterSeq: after})
	if err != nil {
		writeDomainError(rw, r, err, msgBuildNotFound)
		return
	}
	writeJSON(rw, r, http.StatusOK, toLogChunkResponses(chunks))
}

func (l *ReadLog) Route() Route {
	return Route{Pattern: "GET /builds/{id}/logs", Handler: l, Timeout: defaultRouteTimeout}
}
