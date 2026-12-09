package http

import (
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/voloshmiak/ci-server/internal/build"
)

const (
	msgInvalidBuildID  = "invalid build id"
	msgBuildNotFound   = "build not found"
	msgBuildLeaseLost  = "build lease lost"
	msgWorkerIDMissing = "workerId must not be empty"

	defaultRouteTimeout = 10 * time.Second
	createRunTimeout    = 60 * time.Second
	triggerRunTimeout   = 65 * time.Second
)

func buildIDFromPath(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(r.PathValue("id"))
}

func writeBuildError(rw http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, build.ErrLeaseLost):
		writeError(rw, r, http.StatusConflict, msgBuildLeaseLost)
	case errors.Is(err, build.ErrNotFound):
		writeError(rw, r, http.StatusNotFound, msgBuildNotFound)
	default:
		writeInternalError(rw, r, err)
	}
}

func readBuildReport[T interface{ worker() string }](rw http.ResponseWriter, r *http.Request) (uuid.UUID, T, bool) {
	var zero T
	id, err := buildIDFromPath(r)
	if err != nil {
		writeError(rw, r, http.StatusBadRequest, msgInvalidBuildID)
		return uuid.UUID{}, zero, false
	}
	body, err := readJSON[T](rw, r)
	if err != nil {
		writeInvalidBody(rw, r, err)
		return uuid.UUID{}, zero, false
	}
	if body.worker() == "" {
		writeError(rw, r, http.StatusBadRequest, msgWorkerIDMissing)
		return uuid.UUID{}, zero, false
	}
	return id, body, true
}
